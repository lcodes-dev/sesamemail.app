use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::campaigns;
use crate::http::handlers::campaigns as campaign_pages;
use crate::models::{Campaign, MarketingPolicy, User, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut campaign: Campaign,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::launch, &workspace).await?;
    if !campaigns::cancel(&mut campaign).await? {
        invalid!(campaign => "This campaign has already finished.");
    }
    inertia::flash("toast", "Cancelled. Nobody else will get it.")?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}
