use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::inboxes;
use crate::models::{Inbox, InboxPolicy, User, Workspace};

/// The forward is confirmed, or its provider doesn't ask: either way the next step is a test.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut inbox: Inbox,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::manage, &workspace).await?;

    update!(inbox {
        forward_confirmed_at: Some(laravel::now().timestamp()),
    })
    .await?;

    Ok(redirect!(inboxes::show, &workspace, &inbox))
}
