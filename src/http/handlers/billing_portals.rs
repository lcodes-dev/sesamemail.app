use laravel::inertia;
use laravel::prelude::*;

use crate::billing;
use crate::models::{BillingPolicy, BillingSubscription, User, Workspace};

pub async fn store(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Response> {
    if !billing::enabled() {
        return Err(laravel::abort(404));
    }
    user.authorize(BillingPolicy::manage, &workspace).await?;
    let Some(customer_id) = BillingSubscription::of(&workspace)
        .await?
        .and_then(|subscription| subscription.creem_customer_id)
    else {
        return Err(laravel::abort(404));
    };

    Ok(inertia::location(billing::portal(&customer_id).await?)?.into_response())
}
