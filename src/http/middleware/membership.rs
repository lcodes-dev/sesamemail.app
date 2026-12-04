use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::models::{SendingStatus, User, Workspace, WorkspacePolicy};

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

    Ok(next.run(request).await)
}

#[derive(Debug, thiserror::Error, laravel::errors::Status)]
#[error("This workspace is suspended, so nothing in it can be changed.")]
#[status(403)]
struct Suspended;
