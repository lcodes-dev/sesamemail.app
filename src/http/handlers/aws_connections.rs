pub mod verifications;

use laravel::config::Section;
use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::Serialize;

use crate::config::Sesame;
use crate::models::{
    ActorType, Audit, AwsConnection, AwsConnectionPolicy, ConnectionRegion, ConnectionStatus, CredentialMode, Identity,
    ProvisionStep, RegionStatus, StepStatus, Subject, User, WiringStatus, Workspace, WorkspaceRegion,
    WorkspaceRegionStatus, new_external_id, static_keys_allowed,
};
use crate::services::aws::AwsIdentity;
use crate::workflows::ConnectAws;

#[laravel::input]
#[validate(authorize(AwsConnectionPolicy::manage, route("workspace")))]
pub struct SaveConnection {
    #[validate(required)]
    method: CredentialMode,
    #[validate(
        required_if(method, "assume_role"),
        max_length(2048),
        regex(r"\Aarn:aws[a-z-]*:iam::[0-9]{12}:role/[A-Za-z0-9+=,.@_/-]+\z"),
        label = "role ARN"
    )]
    role_arn: Option<String>,
    #[validate(
        required_if(method, "static"),
        regex(r"\A[A-Z0-9]{16,128}\z"),
        label = "access key ID"
    )]
    access_key_id: Option<String>,
    #[validate(required_if(method, "static"), max_length(128), label = "secret access key")]
    secret_access_key: Option<String>,
    #[validate(required, min_items(1), distinct)]
    regions: Vec<String>,
}

#[derive(Serialize)]
struct Methods {
    assume_role: bool,
    #[serde(rename = "static")]
    static_keys: bool,
    workload: bool,
}

#[derive(Serialize)]
struct ConnectionView {
    id: String,
    credential_mode: CredentialMode,
    role_arn: Option<String>,
    access_key_id: Option<String>,
    account_id: Option<String>,
    status: ConnectionStatus,
    last_error: Option<String>,
}

#[derive(Serialize)]
struct RegionView {
    region: String,
    status: RegionStatus,
    wiring_status: WiringStatus,
    wiring_error: Option<String>,
    provision_status: Option<WorkspaceRegionStatus>,
    provision_error: Option<String>,
    max_24h: f64,
}

#[derive(Serialize)]
struct StepView {
    id: String,
    label: String,
    status: StepStatus,
    detail: Option<String>,
}

pub async fn create(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
    sesame: Section<Sesame>,
) -> laravel::Result<Page> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    let workload = identity.workload_identity().await?;
    let existing = AwsConnection::of_workspace(&workspace).await?;
    let selected = match &existing {
        Some(connection) => connection
            .regions()
            .get()
            .await?
            .into_iter()
            .map(|r| r.region)
            .collect(),
        None => vec![workspace.home_region.clone()],
    };

    Ok(inertia::render(
        "aws_connections/Create",
        props! {
            external_id => external_id(&session, &workspace, existing.as_ref()),
            workload_account => workload.as_ref().map(|caller| caller.account_id.clone()),
            methods => Methods {
                assume_role: CredentialMode::AssumeRole.allowed(workload.is_some()),
                static_keys: static_keys_allowed(),
                workload: CredentialMode::Workload.allowed(workload.is_some()),
            },
            regions => sesame.offered_regions(),
            selected,
            connection => existing.map(ConnectionView::from),
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
    sesame: Section<Sesame>,
    Valid(form): Valid<SaveConnection>,
) -> laravel::Result<Redirect> {
    let workload = identity.workload_identity().await?.is_some();
    if !form.method.allowed(workload) {
        invalid!(method => "This connection method isn't available on this server.");
    }
    let offered = sesame.offered_regions();
    if let Some(region) = form.regions.iter().find(|region| !offered.contains(region)) {
        invalid!(regions => format!("{region} isn't offered on this server."));
    }
    if let Some(identity) = workspace
        .identities()
        .filter(Identity::region.is_not_in(&form.regions))
        .first()
        .await?
    {
        invalid!(regions => format!(
            "{} still sends for {}; delete its domains before removing the region.",
            identity.region, identity.name
        ));
    }

    let existing = AwsConnection::of_workspace(&workspace).await?;
    let external_id = external_id(&session, &workspace, existing.as_ref());
    let connection = db::transaction(async |_| save(&workspace, &form, external_id).await).await?;

    let mut audit = Audit::new((ActorType::User, Some(user.id)), "aws_connection.saved");
    audit.workspace_id = Some(workspace.id);
    audit.target = Some(("aws_connection", connection.id.to_string()));
    audit.summary = serde_json::json!({ "credential_mode": form.method, "regions": form.regions });
    audit.record().await?;

    session.forget(&external_id_key(&workspace));
    connect(&workspace, &connection, form.regions).await?;

    Ok(redirect!(show, &workspace, &connection))
}

pub async fn show(workspace: Workspace, connection: AwsConnection) -> laravel::Result<Page> {
    let regions = connection.sorted_regions().await?;
    let provisioning = workspace.regions().get().await?;
    let steps = ProvisionStep::of(&log_subjects(&workspace, &connection).await?).await?;

    Ok(inertia::render(
        "aws_connections/Show",
        props! {
            connection => ConnectionView::from(connection),
            regions => regions
                .into_iter()
                .map(|region| RegionView::new(region, &provisioning))
                .collect::<Vec<_>>(),
            steps => steps.into_iter().map(StepView::from).collect::<Vec<_>>(),
            workspace_slug => workspace.slug,
        },
    ))
}

pub(super) async fn connect(
    workspace: &Workspace,
    connection: &AwsConnection,
    regions: Vec<String>,
) -> laravel::Result<()> {
    ProvisionStep::clear(&log_subjects(workspace, connection).await?).await?;

    let connect = ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions,
    };
    let key = connect.unique_key();
    connect.start().unique(key).await.map(drop)
}

async fn log_subjects(workspace: &Workspace, connection: &AwsConnection) -> laravel::Result<Vec<Subject>> {
    let mut subjects = vec![connection.subject()];
    subjects.extend(workspace.regions().get().await?.iter().map(WorkspaceRegion::subject));

    Ok(subjects)
}

async fn save(workspace: &Workspace, form: &SaveConnection, external_id: String) -> laravel::Result<AwsConnection> {
    Workspace::query()
        .filter(Workspace::id.eq(workspace.id))
        .lock_for_update()
        .first()
        .await?;
    let existing = AwsConnection::of_workspace(workspace).await?;

    let assume_role = form.method == CredentialMode::AssumeRole;
    let static_keys = form.method == CredentialMode::Static;
    let role_arn = form.role_arn.clone().filter(|_| assume_role);
    let external_id = assume_role.then_some(external_id);
    let access_key_id = form.access_key_id.clone().filter(|_| static_keys);
    let secret_access_key = form.secret_access_key.clone().filter(|_| static_keys);

    match existing {
        Some(mut connection) => {
            let credential_version = connection.credential_version + 1;
            update!(connection {
                credential_mode: form.method,
                role_arn: role_arn,
                external_id: external_id,
                access_key_id: access_key_id,
                secret_access_key: secret_access_key,
                credential_version: credential_version,
                account_id: None::<String>,
                status: ConnectionStatus::Pending,
                last_error: None::<String>,
            })
            .await?;

            connection
                .regions()
                .filter(ConnectionRegion::region.is_not_in(&form.regions))
                .delete()
                .await?;

            Ok(connection)
        }
        None => {
            create!(AwsConnection {
                workspace_id: Some(workspace.id),
                credential_mode: form.method,
                role_arn: role_arn,
                external_id: external_id,
                access_key_id: access_key_id,
                secret_access_key: secret_access_key,
                status: ConnectionStatus::Pending,
            })
            .await
        }
    }
}

/// The external ID is shown before the role exists, so it's fixed in the session until the connection saves
/// it. It must never come from the form: a chosen external ID would let one workspace assume another's role.
fn external_id(session: &Session, workspace: &Workspace, existing: Option<&AwsConnection>) -> String {
    if let Some(external_id) = existing.and_then(|connection| connection.external_id.as_deref()) {
        return external_id.to_owned();
    }

    let key = external_id_key(workspace);
    session.get(&key).unwrap_or_else(|| {
        let external_id = new_external_id();
        session.put(&key, &external_id);
        external_id
    })
}

fn external_id_key(workspace: &Workspace) -> String {
    format!("onboarding.external_id.{}", workspace.id)
}

impl From<AwsConnection> for ConnectionView {
    fn from(connection: AwsConnection) -> Self {
        Self {
            id: connection.id.to_string(),
            credential_mode: connection.credential_mode,
            role_arn: connection.role_arn,
            access_key_id: connection.access_key_id,
            account_id: connection.account_id,
            status: connection.status,
            last_error: connection.last_error,
        }
    }
}

impl RegionView {
    fn new(region: ConnectionRegion, provisioning: &[WorkspaceRegion]) -> Self {
        let provisioned = provisioning
            .iter()
            .find(|workspace_region| workspace_region.connection_region_id == region.id);

        Self {
            region: region.region,
            status: region.status,
            wiring_status: region.wiring_status,
            wiring_error: region.wiring_error,
            provision_status: provisioned.map(|workspace_region| workspace_region.status),
            provision_error: provisioned.and_then(|workspace_region| workspace_region.provision_error.clone()),
            max_24h: region.max_24h,
        }
    }
}

impl From<ProvisionStep> for StepView {
    fn from(step: ProvisionStep) -> Self {
        Self {
            id: step.id.to_string(),
            label: step.label,
            status: step.status,
            detail: step.detail,
        }
    }
}
