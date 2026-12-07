use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::campaigns;
use crate::http::handlers::campaigns as campaign_pages;
use crate::models::{Campaign, CampaignStatus, MarketingPolicy, User, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut campaign: Campaign,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::launch, &workspace).await?;
    if campaign.status != CampaignStatus::Draft {
        invalid!(campaign => "This campaign has already been launched.");
    }
    launch(&mut campaign).await?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}

/// Schedules the draft, or starts it when it has no time set, once its sender can still send.
pub async fn launch(campaign: &mut Campaign) -> laravel::Result<()> {
    let sender = match campaigns::ready(campaign).await? {
        Ok(sender) => sender,
        Err(reason) => invalid!(campaign => reason),
    };

    campaigns::launch(campaign, &sender).await?;
    let toast = match campaign.status {
        CampaignStatus::Scheduled => "Scheduled.".to_owned(),
        _ => format!("Launched to {} recipients.", campaign.total),
    };

    inertia::flash("toast", toast)
}
