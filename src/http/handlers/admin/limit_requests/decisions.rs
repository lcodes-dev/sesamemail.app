use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::tenants::{self, Decision};
use crate::http::handlers::admin::limit_requests;
use crate::models::{LimitRequest, PlatformPolicy, User};

#[laravel::input]
#[validate(authorize(PlatformPolicy::handle_tenants))]
pub struct NewDecision {
    approve: bool,
    #[validate(min_value(1))]
    quota: Option<i32>,
    #[validate(max_length(1000))]
    note: Option<String>,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut request: LimitRequest,
    Valid(form): Valid<NewDecision>,
) -> laravel::Result<Redirect> {
    let decision = match (form.approve, form.quota) {
        (true, quota) => Decision::Approve(quota.unwrap_or(request.requested_quota)),
        (false, _) if form.note.as_deref().is_none_or(str::is_empty) => {
            invalid!(note => "Say why, so the tenant knows what to change.");
        }
        (false, _) => Decision::Deny,
    };

    tenants::decide(&mut request, Some(&user), decision, form.note).await?;
    inertia::flash(
        "toast",
        format!(
            "{} was {}.",
            request.reference(),
            if form.approve { "approved" } else { "denied" }
        ),
    )?;

    Ok(redirect!(limit_requests::index))
}
