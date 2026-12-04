use laravel::auth::Authenticate;
use laravel::http::middleware::{LimitBody, ValidateSignature};
use laravel::prelude::*;

use crate::http::guards::McpTokens;
use crate::http::handlers::aws::{cloudformation_template, iam_policy};
use crate::http::handlers::unsubscribes;
use crate::mcp;

pub fn routes(route: &mut Router) {
    route.get("/aws/iam-policy.json", iam_policy::show);
    route.get("/aws/cloudformation.yaml", cloudformation_template::show);
    route
        .middleware(Authenticate::via::<McpTokens>())
        .middleware(LimitBody::megabytes(12))
        .group(|route| {
            route.any("/mcp", mcp::handle);
        });
    route.middleware(ValidateSignature).group(|route| {
        route.post("/u/{contact}/{contact_list}", unsubscribes::store);
    });
}
