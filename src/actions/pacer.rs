use laravel::db;
use laravel::model::update;
use laravel::str::Uuid;
use laravel::time::SignedDuration;

use crate::actions::{audience, templates};
use crate::billing;
use crate::inbound::{self, Token};
use crate::jobs::rate_allows;
use crate::models::{
    Campaign, CampaignRecipient, CampaignStatus, ConnectionRegion, Contact, ContactList, ContactStatus, Feature, Inbox,
    MemberStatus, PolicyParameter, RateBucket, RecipientStatus, SendingStatus, Suppression, TemplateVersion, Workspace,
};
use crate::services::aws::{OutgoingEmail, SendOutcome, SesGateway, Target};

const PLAN_CHANGED: &str = "Paused: plan changed. Add Marketing to keep sending.";

/// How long a throttled recipient waits before each retry; once these run out it fails.
const RETRY_DELAYS: [SignedDuration; 3] = [
    SignedDuration::from_mins(1),
    SignedDuration::from_mins(5),
    SignedDuration::from_mins(15),
];

/// Everything a campaign's sends share, loaded once per tick.
struct Run {
    campaign: Campaign,
    workspace: Workspace,
    list: ContactList,
    version: TemplateVersion,
    region: ConnectionRegion,
    target: Target,
    reply_to: Option<String>,
}

enum Next {
    Continue,
    Stop,
}

/// One tick: each sending campaign sends what its rate allows since the last tick, then finishes if nothing is left.
pub async fn pace() -> laravel::Result<()> {
    let campaigns = Campaign::query()
        .filter(Campaign::status.eq(CampaignStatus::Sending))
        .order_by(Campaign::started_at.asc())
        .get()
        .await?;

    for campaign in campaigns {
        let id = campaign.id;
        give_up_stale(id).await?;
        if let Some(run) = prepare(campaign).await? {
            send_due(&run).await?;
        }
        finish_if_done(id).await?;
    }

    Ok(())
}

async fn prepare(mut campaign: Campaign) -> laravel::Result<Option<Run>> {
    let workspace = Workspace::find_or_fail(campaign.workspace_id).await?;
    if workspace.sending_status == SendingStatus::Paused {
        pause(&mut campaign, "the workspace can't send right now").await?;
        return Ok(None);
    }
    let region = workspace
        .regions()
        .filter(ConnectionRegion::region.eq(&campaign.region))
        .first()
        .await?;
    let Some(region) = region.filter(|region| region.mktg_config_set.is_some()) else {
        pause(&mut campaign, "the sending region isn't ready").await?;
        return Ok(None);
    };

    let reply_to = match campaign.reply_inbox_id {
        Some(inbox_id) => match Inbox::find(inbox_id).await? {
            Some(inbox) => {
                let domain = inbox.identity().first_or_fail().await?;
                Some(inbound::reply_address(
                    &inbox,
                    &domain.name,
                    Token::Campaign(campaign.id),
                ))
            }
            None => None,
        },
        None => None,
    };

    Ok(Some(Run {
        reply_to,
        list: ContactList::find_or_fail(campaign.list_id).await?,
        version: TemplateVersion::find_or_fail(campaign.template_version_id).await?,
        target: Target {
            connection: region.aws_connection_id,
            region: region.region.clone(),
        },
        campaign,
        workspace,
        region,
    }))
}

async fn send_due(run: &Run) -> laravel::Result<()> {
    let key = format!("campaign:{}", run.campaign.id);
    let bucket = RateBucket {
        key: &key,
        rate: run.campaign.rate,
        burst: run.campaign.rate.max(1.0),
    };

    while bucket.take().await? {
        let Some(recipient) = claim(run.campaign.id).await? else {
            break;
        };
        if let Next::Stop = send(run, recipient).await? {
            break;
        }
    }

    Ok(())
}

/// Takes the next due recipient, skipping ones another runner holds.
async fn claim(campaign_id: Uuid) -> laravel::Result<Option<CampaignRecipient>> {
    db::transaction(async |_| {
        let Some(mut recipient) = CampaignRecipient::query()
            .filter(
                CampaignRecipient::campaign_id.eq(campaign_id)
                    & CampaignRecipient::status.eq(RecipientStatus::Queued)
                    & CampaignRecipient::next_attempt_at.le(laravel::now().timestamp()),
            )
            .order_by(CampaignRecipient::next_attempt_at.asc())
            .lock_for_update()
            .skip_locked()
            .first()
            .await?
        else {
            return Ok(None);
        };
        update!(recipient {
            status: RecipientStatus::Sending
        })
        .await?;

        Ok(Some(recipient))
    })
    .await
}

async fn send(run: &Run, mut recipient: CampaignRecipient) -> laravel::Result<Next> {
    let Some(contact) = Contact::find(recipient.contact_id).await? else {
        return settle(&mut recipient, RecipientStatus::Skipped, Some("contact deleted")).await;
    };
    if let Some(reason) = skip_reason(run, &contact).await? {
        return settle(&mut recipient, RecipientStatus::Skipped, Some(reason)).await;
    }
    if !rate_allows(&run.region).await? {
        requeue(&mut recipient, laravel::now().timestamp()).await?;
        return Ok(Next::Stop);
    }
    let stop = if !billing::can_send(&run.workspace).await? {
        Some(billing::REQUIRED)
    } else if !billing::has(&run.workspace, Feature::Marketing).await? {
        Some(PLAN_CHANGED)
    } else {
        None
    };
    if let Some(reason) = stop {
        requeue(&mut recipient, laravel::now().timestamp()).await?;
        let mut campaign = run.campaign.clone();
        pause(&mut campaign, reason).await?;
        return Ok(Next::Stop);
    }

    let email = match compose(run, &contact, &recipient) {
        Ok(email) => email,
        Err(error) => return settle(&mut recipient, RecipientStatus::Failed, Some(&error)).await,
    };
    let ses = laravel::resolve::<dyn SesGateway>().await?;

    match ses.send_email(&run.target, &email).await {
        SendOutcome::Accepted { message_id } => {
            update!(recipient {
                ses_message_id: Some(message_id),
                sent_at: Some(laravel::now().timestamp()),
            })
            .await?;
            settle(&mut recipient, RecipientStatus::Sent, None).await
        }
        SendOutcome::Throttled => {
            retry_later(&mut recipient).await?;
            Ok(Next::Stop)
        }
        SendOutcome::Rejected { code, message } => {
            settle(
                &mut recipient,
                RecipientStatus::Failed,
                Some(&format!("{code}: {message}")),
            )
            .await
        }
        // SES may have the email, so sending again could deliver it twice.
        SendOutcome::AcceptedWithoutId | SendOutcome::ServerError { .. } | SendOutcome::TimedOut => {
            settle(&mut recipient, RecipientStatus::Uncertain, Some("transport_ambiguous")).await
        }
    }
}

/// Someone who left, bounced or was suppressed after launch doesn't get the email.
async fn skip_reason(run: &Run, contact: &Contact) -> laravel::Result<Option<&'static str>> {
    if contact.status != ContactStatus::Active {
        return Ok(Some("contact isn't active"));
    }
    if audience::status_of(&run.list, contact).await? != Some(MemberStatus::Subscribed) {
        return Ok(Some("no longer subscribed"));
    }
    let suppressed = run
        .workspace
        .suppressions()
        .filter(Suppression::email.eq(&contact.email))
        .exists()
        .await?;

    Ok(suppressed.then_some("suppressed"))
}

fn compose(run: &Run, contact: &Contact, recipient: &CampaignRecipient) -> Result<OutgoingEmail, String> {
    let unsubscribe_url = audience::unsubscribe_url(contact, &run.list).map_err(|error| error.to_string())?;
    let preferences_url = audience::preferences_url(contact).map_err(|error| error.to_string())?;
    let vars = templates::contact_vars(
        contact.email.clone(),
        contact.name.clone(),
        contact.attributes.0.clone(),
        &unsubscribe_url,
        &preferences_url,
    );
    let subject = run.campaign.subject_override.as_deref().unwrap_or(&run.version.subject);
    let rendered = templates::render_parts(subject, &run.version.html, run.version.text.as_deref(), &vars)?;

    Ok(OutgoingEmail {
        from: run.campaign.from_address.clone(),
        to: vec![recipient.email.clone()],
        reply_to: run.reply_to.iter().cloned().collect(),
        subject: rendered.subject,
        html: Some(rendered.html),
        text: rendered.text,
        configuration_set: run.region.mktg_config_set.clone().unwrap_or_default(),
        tags: vec![
            ("sesame_campaign".into(), run.campaign.id.to_string()),
            ("sesame_recipient".into(), recipient.id.to_string()),
            ("sesame_workspace".into(), run.workspace.slug.clone()),
        ],
        headers: vec![
            ("List-Unsubscribe".into(), format!("<{unsubscribe_url}>")),
            ("List-Unsubscribe-Post".into(), "List-Unsubscribe=One-Click".into()),
        ],
        ..OutgoingEmail::default()
    })
}

async fn retry_later(recipient: &mut CampaignRecipient) -> laravel::Result<()> {
    let attempts = recipient.attempts + 1;
    let Some(delay) = RETRY_DELAYS.get(attempts as usize - 1) else {
        update!(recipient { attempts: attempts }).await?;
        return settle(recipient, RecipientStatus::Failed, Some("throttled"))
            .await
            .map(drop);
    };
    update!(recipient {
        attempts: attempts,
        last_error: Some("throttled".to_owned()),
    })
    .await?;

    requeue(recipient, laravel::now().timestamp() + *delay).await
}

async fn requeue(recipient: &mut CampaignRecipient, at: laravel::time::Timestamp) -> laravel::Result<()> {
    update!(recipient {
        status: RecipientStatus::Queued,
        next_attempt_at: Some(at),
    })
    .await
    .map(drop)
}

async fn settle(
    recipient: &mut CampaignRecipient,
    status: RecipientStatus,
    error: Option<&str>,
) -> laravel::Result<Next> {
    update!(recipient {
        status: status,
        last_error: error.map(str::to_owned).or(recipient.last_error.clone()),
    })
    .await?;

    Ok(Next::Continue)
}

async fn pause(campaign: &mut Campaign, reason: &str) -> laravel::Result<()> {
    tracing::warn!(campaign = %campaign.id, %reason, "campaign paused");

    update!(campaign {
        status: CampaignStatus::Paused,
        pause_reason: Some(reason.to_owned()),
    })
    .await
    .map(drop)
}

/// A recipient claimed long ago and never settled may or may not have reached SES, so it's uncertain, never resent.
async fn give_up_stale(campaign_id: Uuid) -> laravel::Result<()> {
    let seconds: i64 = PolicyParameter::current("send.stale_claim_seconds").await?;
    let before = laravel::now().timestamp() - SignedDuration::from_secs(seconds);

    update!(CampaignRecipient::query().filter(
        CampaignRecipient::campaign_id.eq(campaign_id)
            & CampaignRecipient::status.eq(RecipientStatus::Sending)
            & CampaignRecipient::updated_at.lt(before)
    ) {
        status: RecipientStatus::Uncertain,
        last_error: Some("recovered_stale_claim".to_owned()),
    })
    .await
    .map(drop)
}

/// Brings the counters up to date, and completes the campaign once nobody is waiting or in flight.
pub async fn finish_if_done(campaign_id: Uuid) -> laravel::Result<()> {
    let (sent, failed, uncertain, queued, sending) = (
        RecipientStatus::Sent,
        RecipientStatus::Failed,
        RecipientStatus::Uncertain,
        RecipientStatus::Queued,
        RecipientStatus::Sending,
    );
    let (sending_campaign, completed, now) = (
        CampaignStatus::Sending,
        CampaignStatus::Completed,
        laravel::now().timestamp(),
    );

    db::query!(
        "UPDATE campaigns SET
             sent = (SELECT COUNT(*) FROM campaign_recipients WHERE campaign_id = {campaign_id} AND status = {sent}),
             failed = (SELECT COUNT(*) FROM campaign_recipients WHERE campaign_id = {campaign_id} AND status = {failed}),
             uncertain = (SELECT COUNT(*) FROM campaign_recipients
                          WHERE campaign_id = {campaign_id} AND status = {uncertain}),
             updated_at = {now}
         WHERE id = {campaign_id}"
    )
    .update()
    .await?;
    db::query!(
        "UPDATE campaigns SET status = {completed}, completed_at = {now}
         WHERE id = {campaign_id} AND status = {sending_campaign}
           AND NOT EXISTS (SELECT 1 FROM campaign_recipients
                           WHERE campaign_id = {campaign_id} AND status IN ({queued}, {sending}))"
    )
    .update()
    .await
    .map(drop)
}
