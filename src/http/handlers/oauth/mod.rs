pub mod authorization_server;
pub mod authorizations;
pub mod clients;
pub mod protected_resource;
pub mod tokens;

use laravel::prelude::*;
use serde_json::json;

/// An OAuth error response, in the shape apps expect from the token and registration endpoints.
fn refuse(error: &str, description: &str) -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "error": error, "error_description": description })),
    )
        .into_response()
}
