use laravel::model::update;
use laravel::prelude::*;
use laravel::time::Timestamp;

use crate::http::handlers::inboxes;
use crate::models::{Inbox, InboxPolicy, User, Workspace};

/// Someone set up the forward in their current email.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut inbox: Inbox,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::manage, &workspace).await?;

    update!(inbox {
        forward_set_up_at: Some(laravel::now().timestamp()),
    })
    .await?;

    Ok(redirect!(inboxes::show, &workspace, &inbox))
}

/// Back to the first step, to change the forward.
pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut inbox: Inbox,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::manage, &workspace).await?;

    update!(inbox {
        forward_set_up_at: None::<Timestamp>,
        forward_confirmed_at: None::<Timestamp>,
        forward_code: None::<String>,
        forward_link: None::<String>,
    })
    .await?;

    Ok(redirect!(inboxes::show, &workspace, &inbox))
}
