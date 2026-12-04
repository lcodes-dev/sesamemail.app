use laravel::db;
use laravel::model::update;

use laravel::str::Uuid;

use crate::actions::pacer;
use crate::models::{
    Campaign, CampaignStatus, ContactStatus, Identity, MemberStatus, RecipientStatus, TemplateApproval, User, Workspace,
};

/// What a campaign needs to start, checked at launch and again when a scheduled one comes due.
pub async fn ready(campaign: &Campaign) -> laravel::Result<Result<Identity, String>> {
    if !public_app_url(&laravel::config().app.url) {
        return Ok(Err(
            "Sesame needs a public https address (APP_URL) so unsubscribe links work.".into(),
        ));
    }
    let workspace = Workspace::find_or_fail(campaign.workspace_id).await?;
    let Some(sender) = workspace
        .identities()
        .filter(Identity::sends_as(&campaign.from_address))
        .first()
        .await?
    else {
        return Ok(Err(format!(
            "{} isn't a verified sender any more.",
            campaign.from_address
        )));
    };
    let approved = TemplateApproval::query()
        .filter(TemplateApproval::template_version_id.eq(campaign.template_version_id))
        .exists()
        .await?;
    if !approved {
        return Ok(Err("This version of the email isn't approved.".into()));
    }

    Ok(Ok(sender))
}

fn public_app_url(url: &str) -> bool {
    let host = url
        .split("://")
        .nth(1)
        .unwrap_or_default()
        .split(['/', ':'])
        .next()
        .unwrap_or_default();

    url.starts_with("https://") || matches!(host, "localhost" | "127.0.0.1") || host.ends_with(".test")
}

/// Starts the campaign now, or holds it until its time comes.
pub async fn launch(campaign: &mut Campaign, sender: &Identity) -> laravel::Result<()> {
    if campaign.scheduled_at.is_some_and(|at| at > laravel::now().timestamp()) {
        return update!(campaign {
            status: CampaignStatus::Scheduled
        })
        .await
        .map(drop);
    }

    start(campaign, sender).await
}

/// Expands the audience into recipients once: subscribed, active, not suppressed. A second call does nothing.
pub async fn start(campaign: &mut Campaign, sender: &Identity) -> laravel::Result<()> {
    let (id, workspace_id, list_id, now) = (
        campaign.id,
        campaign.workspace_id,
        campaign.list_id,
        laravel::now().timestamp(),
    );
    let (draft, scheduled, sending) = (
        CampaignStatus::Draft,
        CampaignStatus::Scheduled,
        CampaignStatus::Sending,
    );
    let (subscribed, active, queued) = (MemberStatus::Subscribed, ContactStatus::Active, RecipientStatus::Queued);
    let (identity_id, region) = (sender.id, sender.region.clone());

    let total = db::transaction(async |tx| {
        let claimed = db::query!(
            tx,
            "UPDATE campaigns SET status = {sending}, started_at = {now}, identity_id = {identity_id},
                    region = {region}, updated_at = {now}
             WHERE id = {id} AND status IN ({draft}, {scheduled})"
        )
        .update()
        .await?;
        if claimed == 0 {
            return Ok(None);
        }

        let total = db::query!(
            tx,
            "INSERT INTO campaign_recipients
                 (id, campaign_id, workspace_id, contact_id, email, status, next_attempt_at, created_at, updated_at)
             SELECT gen_random_uuid(), {id}, {workspace_id}, contacts.id, contacts.email, {queued}, {now}, {now}, {now}
             FROM list_members JOIN contacts ON contacts.id = list_members.contact_id
             WHERE list_members.list_id = {list_id} AND list_members.status = {subscribed}
               AND contacts.status = {active}
               AND NOT EXISTS (SELECT 1 FROM suppressions
                               WHERE suppressions.workspace_id = {workspace_id} AND suppressions.email = contacts.email)
             ON CONFLICT DO NOTHING"
        )
        .update()
        .await? as i32;
        db::query!(tx, "UPDATE campaigns SET total = {total} WHERE id = {id}")
            .update()
            .await?;

        Ok(Some(total))
    })
    .await?;

    *campaign = Campaign::find_or_fail(id).await?;
    if total == Some(0) {
        update!(campaign {
            status: CampaignStatus::Completed,
            completed_at: Some(now),
        })
        .await?;
    }

    Ok(())
}

/// Starts scheduled campaigns whose time has come; one that can no longer start is paused with the reason logged.
pub async fn launch_due() -> laravel::Result<()> {
    let due = Campaign::query()
        .filter(Campaign::status.eq(CampaignStatus::Scheduled) & Campaign::scheduled_at.le(laravel::now().timestamp()))
        .get()
        .await?;

    for mut campaign in due {
        match ready(&campaign).await? {
            Ok(sender) => start(&mut campaign, &sender).await?,
            Err(reason) => {
                tracing::warn!(campaign = %campaign.id, %reason, "scheduled campaign couldn't start");
                update!(campaign {
                    status: CampaignStatus::Paused
                })
                .await?;
            }
        }
    }

    Ok(())
}

/// Stops sending until someone resumes it; queued recipients stay queued.
pub async fn pause(campaign: &mut Campaign, user: &User) -> laravel::Result<bool> {
    if !matches!(campaign.status, CampaignStatus::Sending | CampaignStatus::Scheduled) {
        return Ok(false);
    }

    update!(campaign {
        status: CampaignStatus::Paused,
        paused_by: Some(user.id),
    })
    .await?;

    Ok(true)
}

/// Picks up where it stopped, after checking it can still send. One paused before it started launches afresh.
pub async fn resume(campaign: &mut Campaign) -> laravel::Result<Result<(), String>> {
    if campaign.status != CampaignStatus::Paused {
        return Ok(Err("This campaign isn't paused.".into()));
    }
    let sender = match ready(campaign).await? {
        Ok(sender) => sender,
        Err(reason) => return Ok(Err(reason)),
    };

    if campaign.started_at.is_none() {
        update!(campaign {
            status: CampaignStatus::Draft
        })
        .await?;
        launch(campaign, &sender).await?;
    } else {
        update!(campaign {
            status: CampaignStatus::Sending,
            paused_by: None,
        })
        .await?;
        pacer::finish_if_done(campaign.id).await?;
    }

    Ok(Ok(()))
}

/// Ends the campaign; nobody still waiting gets the email.
pub async fn cancel(campaign: &mut Campaign) -> laravel::Result<bool> {
    if !matches!(
        campaign.status,
        CampaignStatus::Scheduled | CampaignStatus::Sending | CampaignStatus::Paused
    ) {
        return Ok(false);
    }
    let (id, queued, cancelled, now) = (
        campaign.id,
        RecipientStatus::Queued,
        RecipientStatus::Cancelled,
        laravel::now().timestamp(),
    );

    db::query!(
        "UPDATE campaign_recipients SET status = {cancelled}, updated_at = {now}
         WHERE campaign_id = {id} AND status = {queued}"
    )
    .update()
    .await?;
    update!(campaign {
        status: CampaignStatus::Cancelled,
        completed_at: Some(now),
    })
    .await?;
    pacer::finish_if_done(campaign.id).await?;

    Ok(true)
}

/// Puts every failed recipient back in the queue for a fresh set of tries.
pub async fn retry_failed(campaign: &mut Campaign) -> laravel::Result<u64> {
    if !matches!(
        campaign.status,
        CampaignStatus::Sending | CampaignStatus::Paused | CampaignStatus::Completed
    ) {
        return Ok(0);
    }
    let retried = move_failed(campaign.id, RecipientStatus::Queued).await?;
    if retried > 0 && campaign.status == CampaignStatus::Completed {
        update!(campaign {
            status: CampaignStatus::Sending,
            completed_at: None,
        })
        .await?;
    }
    pacer::finish_if_done(campaign.id).await?;
    *campaign = Campaign::find_or_fail(campaign.id).await?;

    Ok(retried)
}

/// Gives up on every failed recipient for good, emptying the dead-letter list.
pub async fn discard_failed(campaign: &mut Campaign) -> laravel::Result<u64> {
    let discarded = move_failed(campaign.id, RecipientStatus::Skipped).await?;
    pacer::finish_if_done(campaign.id).await?;
    *campaign = Campaign::find_or_fail(campaign.id).await?;

    Ok(discarded)
}

async fn move_failed(campaign_id: Uuid, status: RecipientStatus) -> laravel::Result<u64> {
    let (failed, now) = (RecipientStatus::Failed, laravel::now().timestamp());

    db::query!(
        "UPDATE campaign_recipients SET status = {status}, attempts = 0, next_attempt_at = {now}, updated_at = {now}
         WHERE campaign_id = {campaign_id} AND status = {failed}"
    )
    .update()
    .await
}
