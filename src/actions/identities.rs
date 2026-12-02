use laravel::model::{create, update};
use laravel::time::Timestamp;
use laravel::validation::invalid;

use crate::models::{
    ActorType, Audit, ConnectionRegion, Identity, IdentityKind, IdentityStatus, User, Workspace, WorkspaceRegion,
};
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
    let connection_region = ConnectionRegion::find_or_fail(workspace_region.connection_region_id).await?;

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

    let mut audit = Audit::new((ActorType::User, Some(user.id)), "identity.added");
    audit.workspace_id = Some(workspace.id);
    audit.target = Some(("identity", identity.id.to_string()));
    audit.summary = serde_json::json!({ "name": name, "kind": kind, "region": region });
    audit.record().await?;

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

pub async fn verify(identity: &Identity) -> laravel::Result<()> {
    let run = VerifyIdentity {
        identity_id: identity.id,
    };
    let key = run.unique_key();

    run.start().unique(key).claim(check_now(identity.id)).await.map(drop)
}
