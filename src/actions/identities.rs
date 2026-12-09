use laravel::model::{create, update};
use laravel::time::Timestamp;
use laravel::validation::invalid;
use laravel::workflow::{self, Started};

use crate::models::{ActorType, Audit, ConnectionRegion, Identity, IdentityKind, IdentityStatus, User, Workspace};
use crate::services::aws::{SesGateway, Target};
use crate::workflows::{EnableReceiving, VerifyIdentity, check_now};

pub async fn add(
    user: &User,
    workspace: &Workspace,
    kind: IdentityKind,
    name: &str,
    region: &str,
    receiving: bool,
    ses: &dyn SesGateway,
) -> laravel::Result<Identity> {
    let connection_region = workspace
        .regions()
        .filter(ConnectionRegion::region.eq(region))
        .first_or_fail()
        .await?;

    if let Some(existing) = Identity::taken(connection_region.aws_connection_id, region, name).await? {
        let message = if existing.workspace_id == workspace.id {
            format!("{name} is already added in {region}.")
        } else {
            format!("{name} is already in use by another workspace in {region}.")
        };
        invalid!(name => message);
    }

    let target = Target {
        connection: connection_region.aws_connection_id,
        region: region.to_owned(),
    };
    let imported = ses.email_identity(&target, name).await?.is_some();

    let identity = create!(Identity {
        workspace_id: workspace.id,
        connection_region_id: connection_region.id,
        aws_connection_id: connection_region.aws_connection_id,
        region: region,
        kind: kind,
        name: name,
        imported: imported,
        receiving: receiving,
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

/// Receives a verified domain's email at its `in.` sub-domain, which verifies like any domain.
pub async fn receive(
    user: &User,
    workspace: &Workspace,
    domain: &Identity,
    ses: &dyn SesGateway,
) -> laravel::Result<Identity> {
    let name = Identity::receiving_for(&domain.name);
    if let Some(existing) = Identity::taken(domain.aws_connection_id, &domain.region, &name).await?
        && existing.workspace_id == workspace.id
        && existing.receiving
    {
        return Ok(existing);
    }

    let identity = add(user, workspace, IdentityKind::Domain, &name, &domain.region, true, ses).await?;
    let run = EnableReceiving {
        identity_id: identity.id,
    };
    let key = run.unique_key();
    run.start().unique(key).await?;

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

/// SES can't resend a verification email, but creating the identity again sends a fresh link. An imported
/// identity isn't Sesame's to delete, so it's only checked again.
pub async fn resend(identity: &mut Identity, ses: &dyn SesGateway) -> laravel::Result<()> {
    if !identity.imported {
        ses.delete_email_identity(&identity.target(), &identity.name).await?;
    }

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
