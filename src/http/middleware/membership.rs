use laravel::http::{Next, middleware};
use laravel::prelude::*;

use serde_json::json;

use crate::models::{ActorType, Audit, Impersonation, SendingStatus, User, Workspace, WorkspacePolicy};

#[middleware]
pub async fn resolve_membership(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    user.authorize(WorkspacePolicy::view, &workspace).await?;

    if workspace.sending_status == SendingStatus::Suspended && !request.method().is_safe() {
        return Err(laravel::Error::from(Suspended));
    }

    let impersonating =
        Impersonation::current().is_some_and(|impersonation| impersonation.workspace_id == workspace.id);
    if impersonating && !request.method().is_safe() {
        Audit {
            workspace_id: Some(workspace.id),
            ip: Some(request.ip()),
            summary: json!({ "method": request.method().as_str(), "path": request.path() }),
            ..Audit::new((ActorType::PlatformAdmin, Some(user.id)), "impersonation.write")
        }
        .record()
        .await?;
    }

    Ok(next.run(request).await)
}

#[derive(Debug, thiserror::Error, laravel::errors::Status)]
#[error("This workspace is suspended, so nothing in it can be changed.")]
#[status(403)]
struct Suspended;
