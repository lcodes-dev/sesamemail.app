use laravel::prelude::*;
use serde_json::{Value, json};

use super::{authorizations, clients, tokens};
use crate::mcp::oauth;

pub async fn show() -> laravel::Result<Json<Value>> {
    Ok(Json(json!({
        "issuer": oauth::issuer(),
        "authorization_endpoint": route!(authorizations::create)?,
        "token_endpoint": route!(tokens::store)?,
        "registration_endpoint": route!(clients::store)?,
        "client_id_metadata_document_supported": true,
        "response_types_supported": ["code"],
        "grant_types_supported": ["authorization_code", "refresh_token"],
        "code_challenge_methods_supported": ["S256"],
        "token_endpoint_auth_methods_supported": ["none"],
        "authorization_response_iss_parameter_supported": true,
        "scopes_supported": oauth::SCOPE.split(' ').collect::<Vec<_>>(),
    })))
}
