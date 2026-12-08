use laravel::container::Inject;
use laravel::model::{create, update};
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{self, Run, workflow};

use crate::config::Sesame;
use crate::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, CredentialMode, ProvisionStep, RegionStatus, WiringStatus,
    Workspace,
};
use crate::services::aws::{AwsIdentity, SesAccount, SesGateway, THROTTLED_STEP_TRIES};
use crate::workflows::{RequestProductionAccess, WireRegion, failure_message};

#[derive(Queueable)]
pub struct ConnectAws {
    pub connection_id: Uuid,
    pub credential_version: i32,
    pub regions: Vec<String>,
    /// Read every region and keep only those the account already uses, rather than the ones given.
    #[serde(default)]
    pub discover: bool,
}

#[derive(Debug, thiserror::Error)]
#[error("this AWS account is already connected to Sesame")]
struct AccountTaken;

#[derive(Debug, thiserror::Error)]
#[error("use an IAM user's keys, not the root account's")]
struct RootKeys;

#[derive(Debug, thiserror::Error)]
#[error("this connection has domains in another AWS account; delete them before switching accounts")]
struct AccountChanged;

#[workflow(name = "aws.connect")]
impl ConnectAws {
    async fn handle(
        self,
        run: &Run,
        identity: Inject<dyn AwsIdentity>,
        ses: Inject<dyn SesGateway>,
    ) -> laravel::Result<()> {
        run.step("verify identity", self.verify_identity(&*identity)).await?;

        for region in &self.regions {
            run.step(format!("read account {region}"), self.read_account(&*ses, region))
                .tries(THROTTLED_STEP_TRIES)
                .await?;
        }

        let kept = if self.discover {
            run.step("keep regions in use", self.keep_regions_in_use()).await?
        } else {
            self.regions.clone()
        };
        let regions = run.step("mark ready", self.mark_ready(&kept)).await?;

        for &id in &regions {
            run.step(format!("wire {id}"), async move {
                let wire = WireRegion {
                    connection_region_id: id,
                    credential_version: self.credential_version,
                };
                let key = wire.unique_key();
                wire.start().unique(key).await.map(drop)
            })
            .await?;
        }
        run.step("watch reviews", self.watch_reviews(&regions)).await?;

        Ok(())
    }

    async fn failed(self, error: &laravel::Error) -> laravel::Result<()> {
        let mut connection = AwsConnection::find_or_fail(self.connection_id).await?;
        if connection.credential_version != self.credential_version {
            return Ok(());
        }

        update!(connection {
            status: ConnectionStatus::Failed,
            last_error: Some(failure_message(error)),
        })
        .await
        .map(drop)
    }

    /// Checks the connection's credentials, then sets up the given regions; with none, it finds them.
    pub async fn begin(connection: &AwsConnection, mut regions: Vec<String>) -> laravel::Result<()> {
        let discover = regions.is_empty();
        if discover {
            regions = laravel::config().section::<Sesame>().offered_regions();
        }
        ProvisionStep::clear(&[connection.subject()]).await?;

        let connect = ConnectAws {
            connection_id: connection.id,
            credential_version: connection.credential_version,
            regions,
            discover,
        };
        let key = connect.unique_key();
        connect.start().unique(key).await.map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!("aws.connect.{}.v{}", self.connection_id, self.credential_version)
    }

    async fn verify_identity(&self, identity: &dyn AwsIdentity) -> laravel::Result<String> {
        let mut connection = AwsConnection::current(self.connection_id, self.credential_version).await?;
        let target = connection.target(self.regions.first().map_or("", String::as_str));

        let caller = ProvisionStep::track(
            connection.subject(),
            "sts:GetCallerIdentity",
            async {
                let caller = identity.caller_identity(&target).await?;

                if connection.credential_mode == CredentialMode::Static && caller.arn.ends_with(":root") {
                    return Err(workflow::fatal(RootKeys));
                }
                if connection.account_taken(&caller.account_id).await? {
                    return Err(workflow::fatal(AccountTaken));
                }
                if connection.has_identities_outside(&caller.account_id).await? {
                    return Err(workflow::fatal(AccountChanged));
                }
                Ok(caller)
            },
            |caller| Some(format!("account {}", caller.account_id)),
        )
        .await?;

        if connection
            .account_id
            .as_ref()
            .is_some_and(|account| *account != caller.account_id)
        {
            update!(connection.regions() { archived_at: laravel::now() }).await?;
        }
        update!(connection {
            account_id: Some(caller.account_id.clone()),
        })
        .await?;

        Ok(caller.account_id)
    }

    async fn read_account(&self, ses: &dyn SesGateway, region: &str) -> laravel::Result<()> {
        let connection = AwsConnection::current(self.connection_id, self.credential_version).await?;

        let account = ProvisionStep::track(
            connection.subject(),
            format!("ses:GetAccount {region}"),
            async { ses.account(&connection.target(region)).await },
            |account| Some(account_summary(account)),
        )
        .await?;

        ConnectionRegion::update_or_create(
            ConnectionRegion::aws_connection_id.eq(connection.id)
                & ConnectionRegion::region.eq(region)
                & ConnectionRegion::archived_at.is_null(),
            create!(ConnectionRegion {
                workspace_id: connection.workspace_id,
                status: RegionStatus::of(&account),
                pa_case_id: account.review.as_ref().map(|review| review.case_id.clone()),
                pa_review_status: account.review.as_ref().map(|review| review.status),
                wiring_status: WiringStatus::Pending,
                wiring_error: None::<String>,
                enforcement_status: Some(account.enforcement_status.clone()),
                sending_enabled: account.sending_enabled,
                max_24h: account.max_24h,
                max_rate: account.max_rate,
                sent_24h: account.sent_24h,
                quota_checked_at: laravel::now(),
                ..
            }),
        )
        .await
        .map(drop)
    }

    async fn watch_reviews(&self, regions: &[Uuid]) -> laravel::Result<()> {
        let reviewing = ConnectionRegion::query()
            .filter(ConnectionRegion::id.is_in(regions) & ConnectionRegion::status.eq(RegionStatus::Review))
            .pluck(ConnectionRegion::id)
            .await?;

        for id in reviewing {
            let watch = RequestProductionAccess {
                connection_region_id: id,
                credential_version: self.credential_version,
                request: None,
            };
            let key = watch.unique_key();
            watch.start().unique(key).await?;
        }
        Ok(())
    }

    /// A fresh account is in the sandbox everywhere, so a sandbox region that sends nothing isn't one it uses,
    /// unless it's the workspace's home region.
    async fn keep_regions_in_use(&self) -> laravel::Result<Vec<String>> {
        let connection = AwsConnection::current(self.connection_id, self.credential_version).await?;
        let home = Workspace::find_or_fail(connection.workspace_id).await?.home_region;
        let regions = connection.sorted_regions().await?;

        let mut kept: Vec<_> = regions
            .iter()
            .filter(|region| region.status != RegionStatus::Sandbox || region.sent_24h > 0.0 || region.region == home)
            .collect();
        if kept.is_empty() {
            kept.extend(regions.first());
        }

        let ids: Vec<Uuid> = kept.iter().map(|region| region.id).collect();
        // Archived rather than deleted, so past messages keep their region.
        update!(connection.regions().filter(ConnectionRegion::id.is_not_in(&ids)) {
            archived_at: laravel::now(),
        })
        .await?;

        Ok(kept.into_iter().map(|region| region.region.clone()).collect())
    }

    async fn mark_ready(&self, kept: &[String]) -> laravel::Result<Vec<Uuid>> {
        let mut connection = AwsConnection::current(self.connection_id, self.credential_version).await?;

        update!(connection {
            status: ConnectionStatus::Ready,
            last_error: None::<String>,
            last_verified_at: laravel::now(),
        })
        .await?;

        let regions = connection
            .regions()
            .filter(ConnectionRegion::region.is_in(kept))
            .get()
            .await?;

        Ok(regions.into_iter().map(|region| region.id).collect())
    }
}

fn account_summary(account: &SesAccount) -> String {
    let access = if account.production_access {
        "production"
    } else {
        "sandbox"
    };

    format!("{access} · {} / day", thousands(account.max_24h))
}

fn thousands(value: f64) -> String {
    let digits = format!("{:.0}", value.max(0.0));
    let mut grouped = String::new();

    for (index, digit) in digits.chars().enumerate() {
        if index > 0 && (digits.len() - index) % 3 == 0 {
            grouped.push(',');
        }
        grouped.push(digit);
    }

    grouped
}
