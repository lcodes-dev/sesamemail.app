use laravel::inertia;
use laravel::prelude::*;

use crate::actions::tenants::{self, LimitAsk};
use crate::http::handlers::sending_limits;
use crate::models::{LimitRequestPolicy, LimitRequestStatus, User, Workspace};

#[laravel::input]
#[validate(authorize(LimitRequestPolicy::create, route("workspace")))]
pub struct NewRequest {
    #[validate(required)]
    region: String,
    #[validate(required, min_value(1), label = "daily quota")]
    requested_quota: i32,
    #[validate(required, min_length(40), max_length(5000), label = "use case")]
    use_case: String,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<NewRequest>,
) -> laravel::Result<Redirect> {
    let request = tenants::request_limit(
        &user,
        &workspace,
        LimitAsk {
            region: &form.region,
            requested_quota: form.requested_quota,
            use_case: &form.use_case,
        },
    )
    .await?;

    let toast = match request.status {
        LimitRequestStatus::Approved => format!(
            "Your quota in {} is now {} a day.",
            request.region, request.requested_quota
        ),
        _ => format!("{} was sent for review.", request.reference()),
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(sending_limits::show, &workspace))
}
