pub mod oauth;
mod panel;
mod tools;

use laravel::axum::body::Body;
use laravel::axum::extract::Request;
use laravel::context::Context;
use laravel::prelude::*;
use rmcp::transport::streamable_http_server::session::never::NeverSessionManager;
use rmcp::transport::{StreamableHttpServerConfig, StreamableHttpService};

use crate::models::PersonalAccessToken;

pub use panel::panel;
pub use tools::Tools;

/// Stateless: every request carries its token, so any server process can answer it.
pub struct Mcp(StreamableHttpService<Tools, NeverSessionManager>);

impl Mcp {
    pub fn new(app_url: &str) -> Self {
        let host = app_url
            .split("://")
            .nth(1)
            .unwrap_or_default()
            .split('/')
            .next()
            .unwrap_or_default();
        let config = StreamableHttpServerConfig::default()
            .with_legacy_session_mode(false)
            .with_json_response(true)
            .with_allowed_hosts([host.to_owned(), host.split(':').next().unwrap_or_default().to_owned()]);

        Self(StreamableHttpService::new(
            || Ok(Tools),
            NeverSessionManager::default().into(),
            config,
        ))
    }
}

/// rmcp runs tools on its own tasks, so the request's context and token travel with the request to `Tools`.
pub async fn handle(
    Authenticated(token): Authenticated<PersonalAccessToken>,
    mcp: Inject<Mcp>,
    mut request: Request,
) -> laravel::Result<laravel::axum::response::Response> {
    let context = Context::current().ok_or_else(|| laravel::Error::msg("MCP request outside a context"))?;
    request.extensions_mut().insert(context);
    request.extensions_mut().insert(token);

    Ok(mcp.0.handle(request).await.map(Body::new))
}

/// Standard or URL-safe alphabet, padding optional.
fn decode_base64(text: &str) -> Option<Vec<u8>> {
    let mut bytes = Vec::with_capacity(text.len() / 4 * 3);
    let (mut buffer, mut bits) = (0u32, 0);
    for c in text.bytes().filter(|c| !c.is_ascii_whitespace()) {
        let value = match c {
            b'A'..=b'Z' => c - b'A',
            b'a'..=b'z' => c - b'a' + 26,
            b'0'..=b'9' => c - b'0' + 52,
            b'+' | b'-' => 62,
            b'/' | b'_' => 63,
            b'=' => break,
            _ => return None,
        };
        buffer = (buffer << 6 | u32::from(value)) & 0xffff;
        bits += 6;
        if bits >= 8 {
            bits -= 8;
            bytes.push((buffer >> bits) as u8);
        }
    }

    Some(bytes)
}
