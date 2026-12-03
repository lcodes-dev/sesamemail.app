use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;

use crate::models::{ActorType, ApiKey, Audit, Scope, SendingPolicy, User, Workspace};

#[laravel::input]
#[validate(authorize(SendingPolicy::manage, route("workspace")))]
pub struct CreateApiKey {
    #[validate(required, max_length(80))]
    name: String,
    scope: Option<Scope>,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let keys = workspace
        .api_keys()
        .filter(ApiKey::revoked_at.is_null())
        .order_by(ApiKey::created_at.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "api_keys/Index",
        props! {
            keys,
            send_url => format!("{}/v1/send", laravel::config().app.url.trim_end_matches('/')),
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<CreateApiKey>,
) -> laravel::Result<Redirect> {
    let (key, plaintext) = ApiKey::issue(&workspace, &form.name, form.scope.unwrap_or(Scope::Send), &user).await?;

    audit(&user, &key, "api_key.created").await?;
    inertia::flash("api_key", plaintext)?;

    Ok(redirect!(index, &workspace))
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

    Ok(redirect!(index, &workspace))
}

async fn audit(user: &User, key: &ApiKey, action: &'static str) -> laravel::Result<()> {
    Audit {
        workspace_id: Some(key.workspace_id),
        target: Some(("api_key", key.id.to_string())),
        summary: serde_json::json!({ "name": key.name, "scope": key.scope }),
        ..Audit::new((ActorType::User, Some(user.id)), action)
    }
    .record()
    .await
    .map(drop)
}
