use laravel::auth::Authenticate;
use laravel::http::middleware::{LimitBody, Throttle, ValidateSignature};
use laravel::prelude::*;

use crate::http::guards::McpTokens;
use crate::http::handlers::aws::{cloudformation_template, iam_policy};
use crate::http::handlers::oauth::{authorization_server, clients, protected_resource, tokens};
use crate::http::handlers::templates::preview_shares;
use crate::http::handlers::{creem_webhooks, unsubscribes};
use crate::http::middleware::oauth_challenge;
use crate::mcp;

pub fn routes(route: &mut Router) {
    route.get("/aws/iam-policy.json", iam_policy::show);
    route.get("/aws/cloudformation.yaml", cloudformation_template::show);
    route.post("/webhooks/creem", creem_webhooks::store);
    route.get("/.well-known/oauth-protected-resource", protected_resource::show);
    route.get("/.well-known/oauth-protected-resource/mcp", protected_resource::show);
    route.get("/.well-known/oauth-authorization-server", authorization_server::show);
    route
        .post("/oauth/register", clients::store)
        .middleware(Throttle::per_minute(10).bucket("oauth-register"));
    route
        .post("/oauth/token", tokens::store)
        .middleware(Throttle::per_minute(60).bucket("oauth-token"));
    route
        .middleware(oauth_challenge)
        .middleware(Authenticate::via::<McpTokens>())
        .middleware(LimitBody::megabytes(12))
        .group(|route| {
            route.any("/mcp", mcp::handle);
        });
    route.middleware(ValidateSignature).group(|route| {
        route.get("/preview/s/{template_version}", preview_shares::show);
        route.post("/u/{contact}/{contact_list}", unsubscribes::store);
    });
}
