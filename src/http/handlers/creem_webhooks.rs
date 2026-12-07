use laravel::prelude::*;
use serde_json::Value;

use crate::billing;

/// Creem retries until it gets a 2xx, so a tampered or unreadable event answers 4xx and a handled one 200.
pub async fn store(request: Request) -> laravel::Result<StatusCode> {
    if !billing::enabled() {
        return Err(laravel::abort(404));
    }
    let body = request.content().cloned().unwrap_or_default();
    if !billing::verify(&body, request.header("creem-signature").unwrap_or_default()) {
        return Ok(StatusCode::UNAUTHORIZED);
    }
    let Ok(event) = serde_json::from_slice::<Value>(&body) else {
        return Ok(StatusCode::BAD_REQUEST);
    };

    billing::handle(&event).await?;

    Ok(StatusCode::OK)
}
