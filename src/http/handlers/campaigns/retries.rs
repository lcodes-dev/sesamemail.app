use laravel::inertia;
use laravel::prelude::*;

use crate::actions::campaigns;
use crate::http::handlers::campaigns as campaign_pages;
use crate::models::{Campaign, MarketingPolicy, User, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut campaign: Campaign,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::launch, &workspace).await?;
    let retried = campaigns::retry_failed(&mut campaign).await?;
    inertia::flash("toast", format!("Retrying {retried}."))?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}
