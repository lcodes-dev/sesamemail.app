use std::collections::HashSet;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::mcp;
use crate::models::{ActorType, Audit, OauthClient, PersonalAccessToken, User, Workspace};

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    Ok(inertia::render(
        "ai_connections/Index",
        props! {
            connections => connections_of(&user).await?,
            ai => mcp::panel(&user, &workspace).await?,
        },
    ))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    oauth_client: OauthClient,
) -> laravel::Result<Redirect> {
    if PersonalAccessToken::disconnect(user.id, &oauth_client).await? == 0 {
        return Err(laravel::abort(404));
    }
    Audit {
        target: Some(("oauth_client", oauth_client.id.to_string())),
        summary: json!({ "name": oauth_client.name }),
        ..Audit::new((ActorType::User, Some(user.id)), "ai_connection.revoked")
    }
    .record()
    .await?;
    inertia::flash("toast", format!("{} was disconnected.", oauth_client.name))?;

    Ok(redirect!(index, &workspace))
}

/// The AI apps the user signed in to Sesame, one row per app.
pub async fn connections_of(user: &User) -> laravel::Result<Vec<Value>> {
    let tokens = user
        .personal_access_tokens()
        .filter(PersonalAccessToken::oauth_client_id.is_not_null() & PersonalAccessToken::revoked_at.is_null())
        .with((PersonalAccessToken::oauth_client, PersonalAccessToken::workspace))
        .order_by(PersonalAccessToken::created_at.desc())
        .get()
        .await?;

    let mut seen = HashSet::new();
    Ok(tokens
        .iter()
        .filter(|token| seen.insert(token.oauth_client_id))
        .filter_map(|token| {
            let client = token.oauth_client.as_ref()?;
            Some(json!({
                "id": client.id,
                "name": client.name,
                "host": client.host(),
                "workspace": token.workspace.as_ref().map(|workspace| &workspace.name),
                "last_used_at": token.last_used_at.or(Some(token.created_at)),
            }))
        })
        .collect())
}
