use serde_json::{Value, json};

use super::oauth;
use crate::models::{McpCall, PersonalAccessToken, User, Workspace};

/// What the Edit with AI panel shows: the address to add, the AI app the user connected to this workspace, and what
/// AI apps did here lately.
pub async fn panel(user: &User, workspace: &Workspace) -> laravel::Result<Value> {
    let connection = user
        .personal_access_tokens()
        .filter(
            PersonalAccessToken::workspace_id.eq(workspace.id)
                & PersonalAccessToken::oauth_client_id.is_not_null()
                & PersonalAccessToken::revoked_at.is_null(),
        )
        .with(PersonalAccessToken::oauth_client)
        .order_by(PersonalAccessToken::created_at.desc())
        .first()
        .await?;
    let activity: Vec<_> = workspace
        .mcp_calls()
        .order_by(McpCall::created_at.desc())
        .limit(8)
        .get()
        .await?
        .into_iter()
        .map(|call| json!({ "id": call.id, "tool": call.tool, "summary": call.summary, "created_at": call.created_at }))
        .collect();

    Ok(json!({
        "mcp_url": oauth::resource(),
        "reachable": reachable(&oauth::issuer()),
        "connected": connection.and_then(|token| token.oauth_client.as_ref().map(|client| client.name.clone())),
        "activity": activity,
    }))
}

/// The Claude app connects from Anthropic's cloud, so it can only reach a public https address.
fn reachable(issuer: &str) -> bool {
    let host = oauth::host(issuer);

    issuer.starts_with("https://")
        && !(host.is_empty()
            || host == "localhost"
            || host.starts_with("127.")
            || host.starts_with('[')
            || [".localhost", ".test", ".local"]
                .iter()
                .any(|suffix| host.ends_with(suffix)))
}
