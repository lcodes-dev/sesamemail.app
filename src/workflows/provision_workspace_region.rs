use laravel::container::Inject;
use laravel::model::update;
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{self, Run, workflow};

use crate::models::{
    AwsConnection, ConnectionRegion, PolicyParameter, ProvisionStep, Workspace, WorkspaceMode, WorkspaceRegion,
    WorkspaceRegionStatus,
};
use crate::services::aws::{EventDestination, SesGateway, THROTTLED_STEP_TRIES, Target, TenantResource};
use crate::workflows::failure_message;

const DESTINATION: &str = "sesame-events";
const TRANSACTIONAL_EVENTS: [&str; 7] = [
    "SEND",
    "REJECT",
    "BOUNCE",
    "COMPLAINT",
    "DELIVERY",
    "DELIVERY_DELAY",
    "RENDERING_FAILURE",
];
const ENGAGEMENT_EVENTS: [&str; 2] = ["OPEN", "CLICK"];

#[derive(Queueable)]
pub struct ProvisionWorkspaceRegion {
    pub workspace_region_id: Uuid,
    pub credential_version: i32,
}

#[derive(Clone, Copy)]
enum Stream {
    Transactional,
    Marketing,
}

#[workflow(name = "workspace.provision_region")]
impl ProvisionWorkspaceRegion {
    async fn handle(self, run: &Run, ses: Inject<dyn SesGateway>) -> laravel::Result<()> {
        for stream in [Stream::Transactional, Stream::Marketing] {
            run.step(
                format!("create {} configuration set", stream.label()),
                self.create_configuration_set(&*ses, stream),
            )
            .tries(THROTTLED_STEP_TRIES)
            .await?;
            run.step(
                format!("put {} event destination", stream.label()),
                self.put_event_destination(&*ses, stream),
            )
            .tries(THROTTLED_STEP_TRIES)
            .await?;
        }
        let tenant = run.step("read workspace mode", self.serves_tenant()).await?;
        if tenant {
            run.step("create tenant", self.create_tenant(&*ses))
                .tries(THROTTLED_STEP_TRIES)
                .await?;
            for stream in [Stream::Transactional, Stream::Marketing] {
                run.step(
                    format!("associate {} configuration set", stream.label()),
                    self.associate_configuration_set(&*ses, stream),
                )
                .tries(THROTTLED_STEP_TRIES)
                .await?;
            }
            run.step("set reputation policy", self.set_reputation_policy(&*ses))
                .tries(THROTTLED_STEP_TRIES)
                .await?;
        }
        run.step("mark active", self.mark_active()).await?;

        Ok(())
    }

    async fn failed(self, error: &laravel::Error) -> laravel::Result<()> {
        let Some(mut region) = WorkspaceRegion::find(self.workspace_region_id).await? else {
            return Ok(());
        };
        let connection_region = ConnectionRegion::find_or_fail(region.connection_region_id).await?;
        let connection = AwsConnection::find_or_fail(connection_region.aws_connection_id).await?;
        if connection.credential_version != self.credential_version {
            return Ok(());
        }

        update!(region {
            status: WorkspaceRegionStatus::Failed,
            provision_error: Some(failure_message(error)),
        })
        .await
        .map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!(
            "workspace.provision_region.{}.v{}",
            self.workspace_region_id, self.credential_version
        )
    }

    async fn load(&self) -> laravel::Result<Loaded> {
        let region = WorkspaceRegion::find_or_fail(self.workspace_region_id).await?;
        let workspace = Workspace::find_or_fail(region.workspace_id).await?;
        let connection_region = ConnectionRegion::find_or_fail(region.connection_region_id).await?;
        let connection = AwsConnection::current(connection_region.aws_connection_id, self.credential_version).await?;
        let target = connection.target(&region.region);

        Ok(Loaded {
            region,
            workspace,
            connection_region,
            target,
        })
    }

    async fn create_configuration_set(&self, ses: &dyn SesGateway, stream: Stream) -> laravel::Result<()> {
        let Loaded {
            mut region,
            workspace,
            target,
            ..
        } = self.load().await?;
        let name = stream.configuration_set(&workspace);

        ProvisionStep::track(
            region.subject(),
            format!("ses:CreateConfigurationSet {name} · {}", region.region),
            async { ses.create_configuration_set(&target, &name).await },
            |_| None,
        )
        .await?;

        match stream {
            Stream::Transactional => update!(region { config_set: Some(name) }).await?,
            Stream::Marketing => {
                update!(region {
                    mktg_config_set: Some(name)
                })
                .await?
            }
        };

        Ok(())
    }

    async fn put_event_destination(&self, ses: &dyn SesGateway, stream: Stream) -> laravel::Result<()> {
        let Loaded {
            region,
            workspace,
            connection_region,
            target,
        } = self.load().await?;
        let Some(topic_arn) = connection_region.topic_arn else {
            return Err(workflow::fatal(laravel::Error::msg(format!(
                "{} has no event topic; reconnect AWS to wire the region again",
                region.region
            ))));
        };
        let configuration_set = stream.configuration_set(&workspace);
        let destination = EventDestination {
            name: DESTINATION.to_owned(),
            topic_arn,
            event_types: stream.event_types(),
        };

        ProvisionStep::track(
            region.subject(),
            format!(
                "ses:CreateConfigurationSetEventDestination {configuration_set} · {}",
                region.region
            ),
            async {
                ses.put_event_destination(&target, &configuration_set, &destination)
                    .await
            },
            |_| Some(format!("→ {DESTINATION}")),
        )
        .await
    }

    async fn serves_tenant(&self) -> laravel::Result<bool> {
        Ok(self.load().await?.workspace.mode == WorkspaceMode::Tenant)
    }

    async fn create_tenant(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let Loaded {
            mut region,
            workspace,
            target,
            ..
        } = self.load().await?;
        let name = format!("sesame-{}", workspace.slug);

        let arn = ProvisionStep::track(
            region.subject(),
            format!("ses:CreateTenant {name} · {}", region.region),
            async { ses.create_tenant(&target, &name).await },
            |_| Some("with its own suppression list".to_owned()),
        )
        .await?;

        update!(region {
            ses_tenant_name: Some(name),
            ses_tenant_arn: Some(arn),
        })
        .await
        .map(drop)
    }

    async fn associate_configuration_set(&self, ses: &dyn SesGateway, stream: Stream) -> laravel::Result<()> {
        let Loaded {
            region,
            workspace,
            target,
            ..
        } = self.load().await?;
        let tenant = tenant_name(&region)?;
        let resource = TenantResource::ConfigurationSet(stream.configuration_set(&workspace));

        ProvisionStep::track(
            region.subject(),
            format!(
                "ses:CreateTenantResourceAssociation {} · {}",
                resource.name(),
                region.region
            ),
            async { ses.associate_with_tenant(&target, tenant, &resource).await },
            |_| Some(format!("→ {tenant}")),
        )
        .await
    }

    async fn set_reputation_policy(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let Loaded { region, target, .. } = self.load().await?;
        let Some(tenant_arn) = region.ses_tenant_arn.as_deref() else {
            return Err(workflow::fatal(laravel::Error::msg("the SES tenant wasn't created")));
        };
        let policy: String = PolicyParameter::current("tenant.reputation_policy").await?;
        let policy_arn = format!("arn:aws:ses:{}:aws:reputation-policy/{policy}", region.region);

        ProvisionStep::track(
            region.subject(),
            format!("ses:UpdateReputationEntityPolicy · {}", region.region),
            async { ses.put_tenant_reputation_policy(&target, tenant_arn, &policy_arn).await },
            |_| Some(policy.clone()),
        )
        .await
    }

    async fn mark_active(&self) -> laravel::Result<()> {
        let Loaded { mut region, .. } = self.load().await?;

        update!(region {
            status: WorkspaceRegionStatus::Active,
            provision_error: None::<String>,
        })
        .await
        .map(drop)
    }
}

fn tenant_name(region: &WorkspaceRegion) -> laravel::Result<&str> {
    region
        .ses_tenant_name
        .as_deref()
        .ok_or_else(|| workflow::fatal(laravel::Error::msg("the SES tenant wasn't created")))
}

struct Loaded {
    region: WorkspaceRegion,
    workspace: Workspace,
    connection_region: ConnectionRegion,
    target: Target,
}

impl Stream {
    fn label(self) -> &'static str {
        match self {
            Self::Transactional => "transactional",
            Self::Marketing => "marketing",
        }
    }

    fn configuration_set(self, workspace: &Workspace) -> String {
        match self {
            Self::Transactional => format!("sesame-{}", workspace.slug),
            Self::Marketing => format!("sesame-{}-mktg", workspace.slug),
        }
    }

    fn event_types(self) -> Vec<String> {
        let engagement: &[&str] = match self {
            Self::Transactional => &[],
            Self::Marketing => &ENGAGEMENT_EVENTS,
        };

        TRANSACTIONAL_EVENTS
            .iter()
            .chain(engagement)
            .map(|event| (*event).to_owned())
            .collect()
    }
}
