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
    if !campaigns::pause(&mut campaign, &user).await? {
        invalid!(campaign => "Only a scheduled or sending campaign can be paused.");
    }
    inertia::flash("toast", "Paused.")?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut campaign: Campaign,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::launch, &workspace).await?;
    if let Err(reason) = campaigns::resume(&mut campaign).await? {
        invalid!(campaign => reason);
    }
    inertia::flash("toast", "Resumed.")?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}
