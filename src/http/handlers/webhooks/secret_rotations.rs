use laravel::inertia;
use laravel::prelude::*;

use crate::http::handlers::webhooks;
use crate::models::{ActorType, Audit, SendingPolicy, User, WebhookSecret, Workspace};

/// A new signing secret. The old one keeps signing for a day so receivers can switch without dropping events.
pub async fn store(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    WebhookSecret::rotate(workspace.id).await?;
    Audit {
        workspace_id: Some(workspace.id),
        ..Audit::new((ActorType::User, Some(user.id)), "webhook_secret.rotated")
    }
    .record()
    .await?;
    inertia::flash("toast", "New signing secret. The old one keeps signing for 24 hours.")?;

    Ok(redirect!(webhooks::index, &workspace))
}
