pub mod cancellations;
pub mod discards;
pub mod launches;
pub mod pause;
pub mod retries;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use laravel::validation::invalid;
use serde::Serialize;

use crate::billing;
use crate::models::{
    Campaign, CampaignRecipient, CampaignStatus, ConnectionRegion, ContactList, ContactStatus, EventType, Feature,
    Identity, Inbox, MarketingPolicy, MemberStatus, PolicyParameter, RecipientStatus, TemplateKind, TemplateVersion,
    User, Workspace,
};

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct NewCampaign {
    #[validate(required, max_length(255))]
    name: String,
    list_id: Uuid,
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    from_address: String,
    template_version_id: Uuid,
    reply_inbox_id: Option<Uuid>,
    #[validate(max_length(998))]
    subject_override: Option<String>,
    scheduled_at: Option<Timestamp>,
    /// Launch it as soon as it's saved, rather than leaving a draft.
    #[serde(default)]
    launch: bool,
}

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct Throttle {
    #[validate(required, between(0.1, 500.0))]
    rate: f64,
}

/// An approved version of a marketing template, as the new campaign sheet offers it.
#[derive(Serialize, db::FromRow)]
pub struct ApprovedEmail {
    version_id: Uuid,
    template_id: Uuid,
    template: String,
    number: i32,
    subject: String,
    approved_at: Option<Timestamp>,
}

/// A list with how many people a campaign to it reaches: confirmed subscribers who can still receive mail.
#[derive(Serialize, db::FromRow)]
pub struct Audience {
    id: Uuid,
    name: String,
    from_address: Option<String>,
    subscribed: i64,
}

#[derive(Serialize, db::FromRow)]
pub struct Row {
    id: Uuid,
    name: String,
    status: CampaignStatus,
    total: i32,
    sent: i32,
    failed: i32,
    list: String,
    template: String,
    number: i32,
    scheduled_at: Option<Timestamp>,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let workspace_id = workspace.id;
    let campaigns = db::query!(
        "SELECT campaigns.id, campaigns.name, campaigns.status, campaigns.total, campaigns.sent, campaigns.failed,
                campaigns.scheduled_at, contact_lists.name AS list, templates.name AS template,
                template_versions.number
         FROM campaigns
         JOIN contact_lists ON contact_lists.id = campaigns.list_id
         JOIN template_versions ON template_versions.id = campaigns.template_version_id
         JOIN templates ON templates.id = template_versions.template_id
         WHERE campaigns.workspace_id = {workspace_id}
         ORDER BY campaigns.created_at DESC"
    )
    .select_as::<Row>()
    .await?;

    Ok(inertia::render(
        "campaigns/Index",
        props! {
            campaigns,
            lists => audiences(&workspace).await?,
            senders => Identity::sender_options(&workspace).await?,
            emails => approved_emails(&workspace).await?,
            inboxes => reply_inboxes(&workspace).await?,
            reply_inbox_id => workspace
                .campaigns()
                .order_by(Campaign::created_at.desc())
                .first()
                .await?
                .and_then(|last| last.reply_inbox_id),
            can_manage => user.can(MarketingPolicy::manage, &workspace).await?,
        },
    ))
}

#[derive(Serialize, db::FromRow)]
pub struct EventCount {
    event_type: EventType,
    count: i64,
}

#[derive(Serialize, db::FromRow)]
pub struct RecipientCount {
    status: RecipientStatus,
    count: i64,
}

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    campaign: Campaign,
) -> laravel::Result<Page> {
    let campaign_id = campaign.id;
    let recipients = db::query!(
        "SELECT status, COUNT(*) AS count FROM campaign_recipients WHERE campaign_id = {campaign_id} GROUP BY status"
    )
    .select_as::<RecipientCount>()
    .await?;

    let events = db::query!(
        "SELECT event_type, COUNT(*) AS count FROM email_events WHERE campaign_id = {campaign_id} GROUP BY event_type"
    )
    .select_as::<EventCount>()
    .await?;
    let failures = campaign
        .recipients()
        .filter(CampaignRecipient::status.eq(RecipientStatus::Failed))
        .order_by(CampaignRecipient::updated_at.desc())
        .limit(50)
        .get()
        .await?;

    Ok(inertia::render(
        "campaigns/Show",
        props! {
            events,
            failures,
            send_rate => send_rate(&workspace, &campaign.region).await?,
            list => ContactList::find_or_fail(campaign.list_id).await?,
            version => TemplateVersion::find_or_fail(campaign.template_version_id).await?,
            recipients,
            campaign,
            can_manage => user.can(MarketingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<NewCampaign>,
) -> laravel::Result<Redirect> {
    if !workspace
        .contact_lists()
        .filter(ContactList::id.eq(form.list_id))
        .exists()
        .await?
    {
        invalid!(list_id => "Pick one of this workspace's lists.");
    }
    if !approved_emails(&workspace)
        .await?
        .iter()
        .any(|email| email.version_id == form.template_version_id)
    {
        invalid!(template_version_id => "Pick an approved marketing email.");
    }
    let Some(sender) = workspace
        .identities()
        .filter(Identity::sends_as(&form.from_address))
        .first()
        .await?
    else {
        invalid!(from_address => format!("{} isn't a verified sender of this workspace.", form.from_address));
    };
    if let Some(inbox_id) = form.reply_inbox_id
        && !reply_inboxes(&workspace)
            .await?
            .iter()
            .any(|inbox| inbox.id == inbox_id)
    {
        invalid!(reply_inbox_id => "Pick one of this workspace's inboxes.");
    }
    if form.scheduled_at.is_some_and(|at| at <= laravel::now().timestamp()) {
        invalid!(scheduled_at => "Pick a time in the future, or send it now.");
    }

    let mut campaign = create!(Campaign {
        workspace_id: workspace.id,
        name: form.name,
        status: CampaignStatus::Draft,
        list_id: form.list_id,
        template_version_id: form.template_version_id,
        from_address: form.from_address,
        identity_id: Some(sender.id),
        reply_inbox_id: form.reply_inbox_id,
        region: sender.region,
        subject_override: form.subject_override.filter(|subject| !subject.trim().is_empty()),
        scheduled_at: form.scheduled_at,
        created_by: Some(user.id),
    })
    .await?;
    if form.launch {
        launches::launch(&mut campaign).await?;
    }

    Ok(redirect!(show, &workspace, &campaign))
}

/// Sets how many emails a second the campaign sends.
pub async fn update(
    workspace: Workspace,
    mut campaign: Campaign,
    Valid(form): Valid<Throttle>,
) -> laravel::Result<Redirect> {
    update!(campaign { rate: form.rate }).await?;

    Ok(redirect!(show, &workspace, &campaign))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    campaign: Campaign,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::manage, &workspace).await?;
    if !matches!(campaign.status, CampaignStatus::Draft | CampaignStatus::Scheduled) {
        invalid!(campaign => "A campaign that started stays for the record; cancel it instead.");
    }

    campaign.delete().await?;
    inertia::flash("toast", "Campaign deleted.")?;

    Ok(redirect!(index, &workspace))
}

async fn approved_emails(workspace: &Workspace) -> laravel::Result<Vec<ApprovedEmail>> {
    let (workspace_id, marketing) = (workspace.id, TemplateKind::Marketing);

    db::query!(
        "SELECT template_versions.id AS version_id, templates.id AS template_id, templates.name AS template,
                template_versions.number, template_versions.subject,
                (SELECT MAX(created_at) FROM template_approvals
                 WHERE template_version_id = template_versions.id) AS approved_at
         FROM templates JOIN template_versions ON template_versions.id = templates.approved_version_id
         WHERE templates.workspace_id = {workspace_id} AND templates.kind = {marketing}
         ORDER BY templates.name"
    )
    .select_as::<ApprovedEmail>()
    .await
}

async fn audiences(workspace: &Workspace) -> laravel::Result<Vec<Audience>> {
    let (workspace_id, subscribed, active) = (workspace.id, MemberStatus::Subscribed, ContactStatus::Active);

    db::query!(
        "SELECT contact_lists.id, contact_lists.name, contact_lists.from_address,
                (SELECT COUNT(*) FROM list_members JOIN contacts ON contacts.id = list_members.contact_id
                 WHERE list_members.list_id = contact_lists.id AND list_members.status = {subscribed}
                   AND contacts.status = {active}
                   AND NOT EXISTS (SELECT 1 FROM suppressions
                                   WHERE suppressions.workspace_id = {workspace_id}
                                     AND suppressions.email = contacts.email)) AS subscribed
         FROM contact_lists
         WHERE contact_lists.workspace_id = {workspace_id}
         ORDER BY contact_lists.name"
    )
    .select_as::<Audience>()
    .await
}

/// How many emails a second the campaign's region sends in all, shared with transactional mail.
async fn send_rate(workspace: &Workspace, region: &str) -> laravel::Result<Option<f64>> {
    let Some(region) = workspace
        .regions()
        .filter(ConnectionRegion::region.eq(region))
        .first()
        .await?
    else {
        return Ok(None);
    };
    let fraction: f64 = PolicyParameter::current("send.account_rate_fraction").await?;

    Ok(Some(region.max_rate * fraction))
}

#[derive(Serialize)]
pub struct ReplyInbox {
    id: Uuid,
    name: String,
}

/// Inboxes that can collect a campaign's replies, if the plan includes them.
async fn reply_inboxes(workspace: &Workspace) -> laravel::Result<Vec<ReplyInbox>> {
    if !billing::has(workspace, Feature::Mailboxes).await? {
        return Ok(Vec::new());
    }

    Ok(workspace
        .inboxes()
        .order_by(Inbox::name.asc())
        .get()
        .await?
        .into_iter()
        .map(|inbox| ReplyInbox {
            id: inbox.id,
            name: inbox.name,
        })
        .collect())
}
