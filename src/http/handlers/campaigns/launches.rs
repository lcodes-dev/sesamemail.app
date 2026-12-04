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
    let sender = match campaigns::ready(&campaign).await? {
        Ok(sender) => sender,
        Err(reason) => invalid!(campaign => reason),
    };

    campaigns::launch(&mut campaign, &sender).await?;
    let toast = match campaign.status {
        CampaignStatus::Scheduled => "Scheduled.".to_owned(),
        _ => format!("Launched to {} recipients.", campaign.total),
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(campaign_pages::show, &workspace, &campaign))
}
