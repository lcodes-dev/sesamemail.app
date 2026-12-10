use laravel::prelude::*;

use crate::actions;
use crate::http::handlers::inboxes;
use crate::models::{Inbox, InboxPolicy, User, Workspace};

/// Try setting up receiving again, after fixing what made it fail.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    inbox: Inbox,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::manage, &workspace).await?;

    let domain = inbox.identity().first_or_fail().await?;
    if domain.receives_directly {
        actions::identities::enable_receiving(&domain).await?;
    } else if let Some(sub_domain) = inboxes::sub_domain(&workspace, &domain).await? {
        actions::identities::enable_receiving(&sub_domain).await?;
    }

    Ok(redirect!(inboxes::show, &workspace, &inbox))
}
