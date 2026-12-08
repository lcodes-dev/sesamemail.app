use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::billing;
use crate::http::handlers::checkouts::ChosenPlan;
use crate::http::handlers::settings;
use crate::models::{BillingSubscription, Workspace};

/// Adding or removing an add-on, or switching between monthly and yearly, changes the plan.
pub async fn update(workspace: Workspace, Valid(form): Valid<ChosenPlan>) -> laravel::Result<Redirect> {
    if !billing::enabled() {
        return Err(laravel::abort(404));
    }
    let Some(mut subscription) = BillingSubscription::of(&workspace)
        .await?
        .filter(BillingSubscription::allows_sending)
    else {
        invalid!(plan => "Choose a plan first.");
    };
    if (subscription.plan, subscription.interval) == (form.plan, form.interval) {
        return Ok(redirect!(settings::show, &workspace));
    }

    billing::change_plan(&mut subscription, form.plan, form.interval).await?;
    inertia::flash("toast", "Plan changed.")?;

    Ok(redirect!(settings::show, &workspace))
}
