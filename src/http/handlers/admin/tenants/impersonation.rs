use laravel::prelude::*;

use crate::http::handlers::dashboard;
use crate::models::{ActorType, Audit, Impersonation, PlatformPolicy, User, Workspace, WorkspaceMode};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    request: Request,
) -> laravel::Result<Redirect> {
    user.authorize(PlatformPolicy::handle_tenants, ()).await?;
    if workspace.mode != WorkspaceMode::Tenant {
        laravel::abort!(404);
    }

    request.session()?.put(Impersonation::SESSION_KEY, workspace.id);
    Audit {
        workspace_id: Some(workspace.id),
        ip: Some(request.ip()),
        ..Audit::new((ActorType::PlatformAdmin, Some(user.id)), "impersonation.started")
    }
    .record()
    .await?;

    Ok(redirect!(dashboard::show, &workspace))
}
