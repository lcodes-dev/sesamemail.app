use laravel::inertia;
use laravel::prelude::*;

use crate::billing;
use crate::http::handlers::dashboard;
use crate::models::{BillingPolicy, User, Workspace};

pub async fn store(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Response> {
    if !billing::enabled() {
        return Err(laravel::abort(404));
    }
    user.authorize(BillingPolicy::manage, &workspace).await?;

    let url = billing::checkout(&workspace, &user, &route!(dashboard::show, &workspace)?).await?;

    Ok(inertia::location(url)?.into_response())
}
