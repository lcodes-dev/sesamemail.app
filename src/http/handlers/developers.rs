use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::json;

use crate::http::handlers::ai_connections;
use crate::mcp;
use crate::models::{
    ApiKey, MarketingPolicy, PersonalAccessToken, SendingPolicy, User, Webhook, Workspace, WorkspaceMode,
    WorkspaceRegion, WorkspaceRegionStatus,
};

pub async fn show(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let keys = workspace
        .api_keys()
        .filter(ApiKey::revoked_at.is_null())
        .order_by(ApiKey::created_at.desc())
        .get()
        .await?;
    let tokens = user
        .personal_access_tokens()
        .filter(PersonalAccessToken::revoked_at.is_null() & PersonalAccessToken::oauth_client_id.is_null())
        .order_by(PersonalAccessToken::created_at.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "developers/Show",
        props! {
            keys,
            regions => direct_sending(&workspace).await?,
            webhooks => Webhook::health(workspace.id).await?,
            connections => ai_connections::connections(&workspace, &user).await?,
            tokens,
            ai => mcp::panel(&user, &workspace).await?,
            can_edit_templates => user.can(MarketingPolicy::edit, &workspace).await?,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

/// The SMTP hosts and configuration sets for sending straight through SES, which only an own AWS account has.
async fn direct_sending(workspace: &Workspace) -> laravel::Result<Vec<serde_json::Value>> {
    if workspace.mode != WorkspaceMode::Byo {
        return Ok(Vec::new());
    }

    Ok(workspace
        .regions()
        .filter(WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active))
        .order_by(WorkspaceRegion::region.asc())
        .get()
        .await?
        .into_iter()
        .map(|region| {
            json!({
                "region": region.region,
                "smtp_host": format!("email-smtp.{}.amazonaws.com", region.region),
                "configuration_set": region.config_set,
            })
        })
        .collect())
}
