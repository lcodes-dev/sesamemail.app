use laravel::model::{create, update};
use laravel::time::Timestamp;
use laravel::validation::invalid;
use laravel::workflow::{self, Started};

use crate::models::{ActorType, Audit, Identity, IdentityKind, IdentityStatus, User, Workspace, WorkspaceRegion};
use crate::services::aws::SesGateway;
use crate::workflows::{VerifyIdentity, check_now};

pub async fn add(
    user: &User,
    workspace: &Workspace,
    kind: IdentityKind,
    name: &str,
    region: &str,
) -> laravel::Result<Identity> {
    let workspace_region = workspace
        .regions()
        .filter(WorkspaceRegion::region.eq(region))
        .first_or_fail()
        .await?;
    let connection_region = workspace_region.connection_region().first_or_fail().await?;

    if let Some(existing) = Identity::taken(connection_region.aws_connection_id, region, name).await? {
        let message = if existing.workspace_id == workspace.id {
            format!("{name} is already added in {region}.")
        } else {
            format!("{name} is already in use by another workspace in {region}.")
        };
        match kind {
            IdentityKind::Domain => invalid!(name => message),
            IdentityKind::Email => invalid!(email => message),
        }
    }

    let identity = create!(Identity {
        workspace_id: workspace.id,
        workspace_region_id: workspace_region.id,
        aws_connection_id: connection_region.aws_connection_id,
        region: region,
        kind: kind,
        name: name,
        status: IdentityStatus::Pending,
        verify_deadline_at: Identity::verify_deadline().await?,
    })
    .await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("identity", identity.id.to_string())),
        summary: serde_json::json!({ "name": name, "kind": kind, "region": region }),
        ..Audit::new((ActorType::User, Some(user.id)), "identity.added")
    }
    .record()
    .await?;

    verify(&identity).await?;

    Ok(identity)
}

pub async fn restart(identity: &mut Identity) -> laravel::Result<()> {
    update!(identity {
        status: IdentityStatus::Pending,
        last_error: None::<String>,
        check_attempts: 0,
        next_check_at: None::<Timestamp>,
        verify_deadline_at: Identity::verify_deadline().await?,
    })
    .await?;

    verify(identity).await
}

/// SES can't resend a verification email, but creating the identity again sends a fresh link.
pub async fn resend(identity: &mut Identity, ses: &dyn SesGateway) -> laravel::Result<()> {
    if let Some(tenant) = identity.workspace_region().first_or_fail().await?.ses_tenant_name {
        ses.dissociate_from_tenant(&identity.target(), &tenant, &identity.tenant_resource())
            .await?;
    }
    ses.delete_email_identity(&identity.target(), &identity.name).await?;

    let run = VerifyIdentity {
        identity_id: identity.id,
    };
    let key = run.unique_key();
    if let Started::Existing(run_id) = run.start().unique(key).claim(check_now(identity.id)).await? {
        workflow::cancel(run_id)
            .reason("resending the verification email")
            .await?;
    }

    restart(identity).await
}

pub async fn verify(identity: &Identity) -> laravel::Result<()> {
    let run = VerifyIdentity {
        identity_id: identity.id,
    };
    let key = run.unique_key();

    run.start().unique(key).claim(check_now(identity.id)).await.map(drop)
}
