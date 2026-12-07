use std::collections::HashSet;

use laravel::inertia;
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::http::handlers::developers;
use crate::models::{Ability, ActorType, Audit, OauthClient, PersonalAccessToken, User, Workspace};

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

    Ok(redirect!(developers::show, &workspace))
}

/// The AI apps members signed in to this workspace, one row per app and person.
pub async fn connections(workspace: &Workspace, user: &User) -> laravel::Result<Vec<Value>> {
    let tokens = PersonalAccessToken::query()
        .filter(
            PersonalAccessToken::workspace_id.eq(workspace.id)
                & PersonalAccessToken::oauth_client_id.is_not_null()
                & PersonalAccessToken::revoked_at.is_null(),
        )
        .with((PersonalAccessToken::oauth_client, PersonalAccessToken::user))
        .order_by(PersonalAccessToken::created_at.desc())
        .get()
        .await?;

    let mut seen = HashSet::new();
    Ok(tokens
        .iter()
        .filter(|token| seen.insert((token.user_id, token.oauth_client_id)))
        .filter_map(|token| {
            let client = token.oauth_client.as_ref()?;
            Some(json!({
                "id": client.id,
                "name": client.name,
                "connected_by": token.user.name,
                "mine": token.user_id == user.id,
                "can_write": token.can(Ability::TemplatesWrite),
                "last_used_at": token.last_used_at.unwrap_or(token.created_at),
            }))
        })
        .collect())
}
