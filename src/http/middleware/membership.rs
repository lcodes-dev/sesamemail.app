use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::models::{User, Workspace, WorkspacePolicy};

/// Lets a request into `/w/{workspace}` only for active members; anyone else gets a 404.
#[middleware]
pub async fn resolve_membership(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    user.authorize(WorkspacePolicy::view, &workspace).await?;

    Ok(next.run(request).await)
}
