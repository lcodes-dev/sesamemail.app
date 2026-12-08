use laravel::inertia;
use laravel::prelude::*;

use crate::billing;
use crate::http::handlers::dashboard;
use crate::models::{BillingPolicy, Interval, Plan, User, Workspace};

#[laravel::input]
#[validate(authorize(BillingPolicy::manage, route("workspace")))]
pub struct ChosenPlan {
    #[validate(required)]
    pub plan: Plan,
    #[validate(required)]
    pub interval: Interval,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<ChosenPlan>,
) -> laravel::Result<Response> {
    if !billing::enabled() {
        return Err(laravel::abort(404));
    }

    let success_url = route!(dashboard::show, &workspace)?;
    let url = billing::checkout(&workspace, &user, form.plan, form.interval, &success_url).await?;

    Ok(inertia::location(url)?.into_response())
}
