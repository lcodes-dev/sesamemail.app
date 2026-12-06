use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::developers;
use crate::models::{ActorType, ApiKey, Audit, SendingPolicy, User, Workspace};

#[laravel::input]
#[validate(authorize(SendingPolicy::manage, route("workspace")))]
pub struct CreateApiKey {
    #[validate(required, max_length(80))]
    name: String,
}

/// API keys moved to the Developers page.
pub async fn index(workspace: Workspace) -> Redirect {
    redirect!(developers::show, &workspace)
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<CreateApiKey>,
) -> laravel::Result<Redirect> {
    let (key, plaintext) = ApiKey::issue(&workspace, &form.name, &user).await?;

    audit(&user, &key, "api_key.created").await?;
    inertia::flash("api_key", plaintext)?;

    Ok(redirect!(developers::show, &workspace))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut api_key: ApiKey,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    update!(api_key {
        revoked_at: Some(laravel::now())
    })
    .await?;
    audit(&user, &api_key, "api_key.revoked").await?;
    inertia::flash("toast", format!("{} was revoked.", api_key.name))?;

    Ok(redirect!(developers::show, &workspace))
}

async fn audit(user: &User, key: &ApiKey, action: &'static str) -> laravel::Result<()> {
    Audit {
        workspace_id: Some(key.workspace_id),
        target: Some(("api_key", key.id.to_string())),
        summary: serde_json::json!({ "name": key.name }),
        ..Audit::new((ActorType::User, Some(user.id)), action)
    }
    .record()
    .await
    .map(drop)
}
