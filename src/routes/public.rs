use laravel::prelude::*;

use crate::http::handlers::aws::{cloudformation_template, iam_policy};

pub fn routes(route: &mut Router) {
    route.get("/aws/iam-policy.json", iam_policy::show);
    route.get("/aws/cloudformation.yaml", cloudformation_template::show);
}
