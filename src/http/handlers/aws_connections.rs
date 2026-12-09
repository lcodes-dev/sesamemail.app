pub mod stacks;
pub mod verifications;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde::Serialize;

use crate::http::handlers::dashboard;
use crate::models::{
    ActorType, Audit, AwsConnection, AwsConnectionPolicy, ConnectionRegion, ConnectionStatus, CredentialMode,
    ProvisionStep, RegionStatus, User, WiringStatus, Workspace, external_id_digest, new_external_id,
};
use crate::onboarding::Onboarding;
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
}

#[derive(Serialize)]
struct Methods {
    assume_role: bool,
    #[serde(rename = "static")]
    static_keys: bool,
    workload: bool,
}

/// The one-click way in, when this server offers it.
#[derive(Serialize)]
struct Stack {
    /// The console link for each region the stack can go in; it goes where the customer sends from.
    links: Vec<StackLink>,
    region: String,
    link_expired: bool,
}

#[derive(Serialize)]
struct StackLink {
    region: String,
    launch_url: String,
}

#[derive(Serialize)]
struct RegionView {
    region: String,
    status: RegionStatus,
    wiring_status: WiringStatus,
    wiring_error: Option<String>,
}

pub async fn create(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
) -> laravel::Result<Page> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    let workload = identity.workload_identity().await?;
    let existing = AwsConnection::of_workspace(&workspace).await?;
    let external_id = external_id(&session, &workspace, existing.as_ref());
    let stack = Onboarding::of_server(&*identity).await?.map(|onboarding| {
        let name = stack_name(&workspace, &external_id);
        let region = match onboarding.regions.contains(&workspace.home_region) {
            true => workspace.home_region.clone(),
            false => onboarding.regions.first().cloned().unwrap_or_default(),
        };
        Stack {
            links: onboarding
                .regions
                .iter()
                .map(|region| StackLink {
                    region: region.clone(),
                    launch_url: onboarding.launch_url(region, &name, &external_id),
                })
                .collect(),
            region,
            link_expired: existing.as_ref().is_some_and(AwsConnection::link_expired),
        }
    });

    Ok(inertia::render(
        "aws_connections/Create",
        props! {
            external_id,
            stack,
            workload_account => workload.as_ref().map(|caller| caller.account_id.clone()),
            methods => Methods {
                assume_role: CredentialMode::AssumeRole.allowed(workload.is_some()),
                static_keys: CredentialMode::Static.allowed(workload.is_some()),
                workload: CredentialMode::Workload.allowed(workload.is_some()),
            },
            problem => existing.as_ref().and_then(Problem::of),
            regions => match &existing {
                Some(connection) => connection.sorted_regions().await?,
                None => Vec::new(),
            },
            connection => existing,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
    Valid(form): Valid<SaveConnection>,
) -> laravel::Result<Redirect> {
    let workload = identity.workload_identity().await?.is_some();
    if !form.method.allowed(workload) {
        invalid!(method => "This connection method isn't available on this server.");
    }

    let existing = AwsConnection::of_workspace(&workspace).await?;
    let external_id = external_id(&session, &workspace, existing.as_ref());
    let connection = db::transaction(async |_| save(&workspace, &form, external_id).await).await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("aws_connection", connection.id.to_string())),
        summary: serde_json::json!({ "credential_mode": form.method }),
        ..Audit::new((ActorType::User, Some(user.id)), "aws_connection.saved")
    }
    .record()
    .await?;

    session.forget(&external_id_key(&workspace));
    ConnectAws::begin(&connection, connection.region_names().await?).await?;

    Ok(match form.method {
        CredentialMode::Workload => redirect!(dashboard::show, &workspace),
        _ => redirect!(create, &workspace),
    })
}

pub async fn show(connection: AwsConnection) -> laravel::Result<Page> {
    let regions = connection.sorted_regions().await?;
    let steps = ProvisionStep::of(&[connection.subject()]).await?;

    Ok(inertia::render(
        "aws_connections/Show",
        props! {
            regions => regions.into_iter().map(RegionView::from).collect::<Vec<_>>(),
            connection,
            steps,
        },
    ))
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
    let external_id_digest = external_id.as_deref().map(external_id_digest);
    let credentials_saved_at = (assume_role || static_keys).then(|| laravel::now().timestamp());

    let connection = match existing {
        // The account stays until the new credentials are checked, so the check can tell an account change.
        Some(mut connection) => {
            let credential_version = connection.credential_version + 1;
            update!(connection {
                credential_mode: form.method,
                role_arn: role_arn,
                external_id: external_id,
                external_id_digest: external_id_digest,
                access_key_id: access_key_id,
                secret_access_key: secret_access_key,
                credentials_saved_at: credentials_saved_at,
                credential_version: credential_version,
                status: ConnectionStatus::Pending,
                last_error: None::<String>,
            })
            .await?;
            connection
        }
        None => {
            create!(AwsConnection {
                workspace_id: workspace.id,
                credential_mode: form.method,
                role_arn: role_arn,
                external_id: external_id,
                external_id_digest: external_id_digest,
                access_key_id: access_key_id,
                secret_access_key: secret_access_key,
                credentials_saved_at: credentials_saved_at,
                status: ConnectionStatus::Pending,
            })
            .await?
        }
    };

    Ok(connection)
}

/// The external ID is shown before the role exists, so it's fixed in the session until the connection saves
/// it. It must never come from the form: a chosen external ID would let one workspace assume another's role.
/// An expired console link gets a fresh one, so a stack made from the old link is turned away.
fn external_id(session: &Session, workspace: &Workspace, existing: Option<&AwsConnection>) -> String {
    let saved = existing.filter(|connection| !connection.link_expired());
    if let Some(external_id) = saved.and_then(|connection| connection.external_id.as_deref()) {
        return external_id.to_owned();
    }

    let key = external_id_key(workspace);
    session.get(&key).unwrap_or_else(|| {
        let external_id = new_external_id();
        session.put(&key, &external_id);
        external_id
    })
}

/// Each link names its own stack, so a failed stack left in the console never blocks the next try.
fn stack_name(workspace: &Workspace, external_id: &str) -> String {
    let attempt = &external_id[external_id.len().saturating_sub(6)..];
    format!("Sesame-{}-{attempt}", workspace.slug)
}

fn external_id_key(workspace: &Workspace) -> String {
    format!("onboarding.external_id.{}", workspace.id)
}

impl From<ConnectionRegion> for RegionView {
    fn from(region: ConnectionRegion) -> Self {
        Self {
            region: region.region,
            status: region.status,
            wiring_status: region.wiring_status,
            wiring_error: region.wiring_error,
        }
    }
}

/// What went wrong with the last test, in words that point at the likely fix.
#[derive(Serialize)]
struct Problem {
    title: &'static str,
    detail: String,
    code: Option<String>,
}

impl Problem {
    fn of(connection: &AwsConnection) -> Option<Self> {
        if connection.status != ConnectionStatus::Failed {
            return None;
        }
        let error = connection.last_error.clone().unwrap_or_default();
        let denied = error
            .strip_prefix("access denied — add ")
            .and_then(|rest| rest.strip_suffix(" to the IAM policy"));

        Some(match (denied, connection.credential_mode) {
            (Some(action), CredentialMode::AssumeRole) if action.starts_with("sts:") => Self {
                title: "Sesame couldn’t assume this role",
                detail: "The role exists, but its trust policy doesn’t list this server’s external ID, so AWS refused \
                         access. Re-run the stack with the external ID shown above, then test again."
                    .to_owned(),
                code: Some("AccessDenied · sts:AssumeRole".to_owned()),
            },
            (Some(action), _) if action.starts_with("sts:") => Self {
                title: "AWS refused these credentials",
                detail: "Check that the access keys belong to an active IAM user, then test again.".to_owned(),
                code: Some(format!("AccessDenied · {action}")),
            },
            (Some(action), _) => Self {
                title: "Sesame can’t manage SES with these credentials",
                detail: format!(
                    "They’re missing {action}. Re-run the stack, or add it to the IAM policy, then test again."
                ),
                code: Some(format!("AccessDenied · {action}")),
            },
            (None, _) => Self {
                title: "Sesame couldn’t connect",
                detail: format!("{}.", upper_first(&error)),
                code: None,
            },
        })
    }
}

fn upper_first(text: &str) -> String {
    let mut chars = text.chars();
    chars
        .next()
        .map(|first| first.to_uppercase().chain(chars).collect())
        .unwrap_or_default()
}
