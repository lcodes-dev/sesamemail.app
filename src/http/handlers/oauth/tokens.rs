use laravel::prelude::*;
use serde_json::json;

use super::refuse;
use crate::mcp::oauth::{self, Grant};
use crate::models::{ACCESS_LIFETIME, OauthClient, PersonalAccessToken};

#[laravel::input]
pub struct TokenRequest {
    grant_type: Option<String>,
    client_id: Option<String>,
    code: Option<String>,
    redirect_uri: Option<String>,
    code_verifier: Option<String>,
    refresh_token: Option<String>,
}

pub async fn store(request: Request) -> laravel::Result<Response> {
    let input: TokenRequest = request.parse()?;
    let client = match &input.client_id {
        Some(client_id) => oauth::client(client_id).await?,
        None => None,
    };
    let Some(client) = client else {
        return Ok(refuse("invalid_client", "Unknown client_id."));
    };
    let tokens = match input.grant_type.as_deref() {
        Some("authorization_code") => exchange(&client, &input).await?,
        Some("refresh_token") => {
            PersonalAccessToken::rotate(&client, input.refresh_token.as_deref().unwrap_or_default()).await?
        }
        _ => {
            return Ok(refuse(
                "unsupported_grant_type",
                "Use authorization_code or refresh_token.",
            ));
        }
    };
    let Some((access_token, refresh_token)) = tokens else {
        return Ok(refuse(
            "invalid_grant",
            "The code or refresh token is invalid, expired or already used.",
        ));
    };

    Ok(Json(json!({
        "access_token": access_token,
        "token_type": "Bearer",
        "expires_in": ACCESS_LIFETIME.as_secs(),
        "refresh_token": refresh_token,
        "scope": oauth::SCOPE,
    }))
    .with_header("cache-control", "no-store"))
}

async fn exchange(client: &OauthClient, input: &TokenRequest) -> laravel::Result<Option<(String, String)>> {
    let Some(grant) = Grant::redeem(input.code.as_deref().unwrap_or_default()).await? else {
        return Ok(None);
    };
    if grant.client_id != client.client_id
        || input.redirect_uri.as_deref() != Some(&grant.redirect_uri)
        || !grant.verifies(input.code_verifier.as_deref().unwrap_or_default())
    {
        return Ok(None);
    }

    PersonalAccessToken::connect(grant.user_id, client, grant.workspace_id)
        .await
        .map(Some)
}
