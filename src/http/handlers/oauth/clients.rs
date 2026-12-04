use laravel::db;
use laravel::http::Created;
use laravel::model::create;
use laravel::prelude::*;
use laravel::str;
use serde_json::json;

use super::refuse;
use crate::models::{OauthClient, acceptable_redirect};

#[laravel::input]
pub struct Registration {
    client_name: Option<String>,
    #[serde(default)]
    redirect_uris: Vec<String>,
}

/// Dynamic client registration, for apps that don't host a client metadata document.
pub async fn store(request: Request) -> laravel::Result<Response> {
    let registration: Registration = request.json()?;
    if registration.redirect_uris.is_empty() || !registration.redirect_uris.iter().all(|uri| acceptable_redirect(uri)) {
        return Ok(refuse(
            "invalid_redirect_uri",
            "Redirect URIs must be https, http to localhost, or an app's own scheme.",
        ));
    }
    let name = registration
        .client_name
        .filter(|name| !name.trim().is_empty())
        .map_or_else(|| "AI app".to_owned(), |name| name.trim().chars().take(80).collect());

    let client = create!(OauthClient {
        client_id: format!("ssm_client_{}", str::random(24)),
        name: name,
        redirect_uris: db::Json(registration.redirect_uris),
    })
    .await?;

    Ok(Created(json!({
        "client_id": client.client_id,
        "client_name": client.name,
        "redirect_uris": client.redirect_uris.0,
        "grant_types": ["authorization_code", "refresh_token"],
        "response_types": ["code"],
        "token_endpoint_auth_method": "none",
    }))
    .into_response())
}
