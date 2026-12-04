use laravel::http::middleware::ValidateSignature;
use laravel::prelude::*;

use crate::http::handlers::aws::{cloudformation_template, iam_policy};
use crate::http::handlers::unsubscribes;

pub fn routes(route: &mut Router) {
    route.get("/aws/iam-policy.json", iam_policy::show);
    route.get("/aws/cloudformation.yaml", cloudformation_template::show);
    route.middleware(ValidateSignature).group(|route| {
        route.post("/u/{contact}/{contact_list}", unsubscribes::store);
    });
}
