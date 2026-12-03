use laravel::inertia;
use laravel::model::{create, update};
use laravel::prelude::*;

use crate::http::handlers::webhooks;
use crate::models::{ActorType, Audit, SendingPolicy, User, WebhookSecret, Workspace};
use crate::webhooks::ROTATION_OVERLAP;

/// A new signing secret. The old one keeps signing for a day so receivers can switch without dropping events.
pub async fn store(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    let fresh = WebhookSecret::generate();
    let now = laravel::now().timestamp();
    match WebhookSecret::find(workspace.id).await? {
        Some(mut secret) => {
            let previous = secret.secret.to_string();
            update!(secret {
                secret: fresh.clone(),
                previous_secret: Some(previous),
                previous_expires_at: Some(now + ROTATION_OVERLAP),
                rotated_at: Some(now),
            })
            .await?;
        }
        None => {
            create!(WebhookSecret {
                workspace_id: workspace.id,
                secret: fresh.clone(),
                rotated_at: Some(now)
            })
            .await?;
        }
    }
    Audit {
        workspace_id: Some(workspace.id),
        ..Audit::new((ActorType::User, Some(user.id)), "webhook_secret.rotated")
    }
    .record()
    .await?;
    inertia::flash("signing_secret", fresh)?;

    Ok(redirect!(webhooks::index, &workspace))
}
