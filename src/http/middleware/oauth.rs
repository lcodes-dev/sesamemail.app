use laravel::http::{Next, Request, Response, middleware};
use laravel::prelude::*;

use crate::mcp::oauth;

/// Tells an AI app that calls `/mcp` without a valid token where to find out how to sign in.
#[middleware]
pub async fn oauth_challenge(request: Request, next: Next) -> Response {
    let response = next.run(request).await;
    if response.status() != StatusCode::UNAUTHORIZED {
        return response;
    }

    response.with_header(
        "www-authenticate",
        format!(
            r#"Bearer resource_metadata="{}/.well-known/oauth-protected-resource/mcp""#,
            oauth::issuer()
        ),
    )
}
