use laravel::prelude::*;
use serde_json::{Value, json};

use crate::mcp::oauth;

pub async fn show() -> Json<Value> {
    Json(json!({
        "resource": oauth::resource(),
        "resource_name": "Sesame",
        "authorization_servers": [oauth::issuer()],
        "scopes_supported": oauth::SCOPE.split(' ').collect::<Vec<_>>(),
        "bearer_methods_supported": ["header"],
    }))
}
