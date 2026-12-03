use laravel::inertia;
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::webhooks;
use crate::models::{SendingPolicy, User, Webhook, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    webhook: Webhook,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    let data = json!({ "message": "This is a test from Sesame." });
    crate::webhooks::queue(&workspace, &webhook, "test", None, data).await?;
    inertia::flash("toast", format!("Test sent to {}.", webhook.url))?;

    Ok(redirect!(webhooks::index, &workspace))
}
