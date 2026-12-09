use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;

use crate::billing;
use crate::models::{
    ApiKey, AwsConnection, AwsConnectionPolicy, BillingPolicy, CampaignStatus, ConnectionRegion, EmailEvent,
    EndpointHealth, EventType, Identity, RecipientStatus, RegionStatus, SendingStatus, User, VersionSource, Webhook,
    WiringStatus, Workspace,
};

/// A campaign under way, for "Sending now", with how its delivered mail is doing.
#[derive(Serialize, db::FromRow)]
struct SendingNow {
    id: Uuid,
    name: String,
    list_name: String,
    status: CampaignStatus,
    total: i32,
    sent: i32,
    failed: i32,
    rate: f64,
    remaining: i64,
    delivered: i64,
    opened: i64,
    clicked: i64,
    unsubscribed: i64,
}

#[derive(Serialize, db::FromRow)]
struct LatestEvent {
    id: Uuid,
    event_type: EventType,
    recipient: String,
    email: Option<String>,
    occurred_at: Timestamp,
}

/// A template whose newest draft came from an AI app and waits for a person.
#[derive(Serialize, db::FromRow)]
struct AiDraft {
    id: Uuid,
    name: String,
    app: Option<String>,
    issues: i32,
}

/// An inbox at a glance: what's open, who's on it, and how long the oldest customer has waited.
#[derive(Serialize, db::FromRow)]
struct InboxSummary {
    id: Uuid,
    name: String,
    receiving: bool,
    open: i64,
    unassigned: i64,
    urgent: i64,
    oldest_waiting: Option<Timestamp>,
}

#[derive(Serialize)]
struct RegionCard {
    region: String,
    status: WiringStatus,
    access: RegionStatus,
    max_24h: f64,
    max_rate: f64,
    sent_24h: f64,
    error: Option<String>,
}

pub async fn show(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let connection = AwsConnection::of_workspace(&workspace).await?;
    let problems = match &connection {
        Some(connection) => wiring_problems(connection).await?,
        None => Vec::new(),
    };
    let regions = workspace
        .regions()
        .order_by(ConnectionRegion::region.asc())
        .get()
        .await?;
    let identities = workspace
        .identities()
        .order_by(Identity::created_at.asc())
        .get()
        .await?;
    let failing_webhooks: Vec<_> = Webhook::health(workspace.id)
        .await?
        .into_iter()
        .filter(EndpointHealth::failing)
        .collect();

    let paused =
        (workspace.sending_status == SendingStatus::Paused).then(|| workspace.status_note.clone().unwrap_or_default());

    Ok(inertia::render(
        "Dashboard",
        props! {
            connection,
            regions => regions.into_iter().map(RegionCard::from).collect::<Vec<_>>(),
            problems,
            identities,
            stats => EmailEvent::stats(Some(workspace.id)).await?,
            failing_webhooks,
            sending => sending_now(&workspace).await?,
            latest_events => latest_events(&workspace).await?,
            ai_drafts => ai_drafts(&workspace).await?,
            inboxes => inboxes(&workspace).await?,
            first_run => !workspace.email_events().exists().await?,
            has_templates => workspace.templates().exists().await?,
            billing => billing::summary(&workspace).await?,
            can_manage_billing => user.can(BillingPolicy::manage, &workspace).await?,
            has_keys => workspace.api_keys().filter(ApiKey::revoked_at.is_null()).exists().await?,
            paused,
            can_resume => user.can(AwsConnectionPolicy::manage, &workspace).await?,
        },
    ))
}

async fn sending_now(workspace: &Workspace) -> laravel::Result<Vec<SendingNow>> {
    let (workspace_id, sending, paused) = (workspace.id, CampaignStatus::Sending, CampaignStatus::Paused);
    let (queued, in_flight) = (RecipientStatus::Queued, RecipientStatus::Sending);

    db::query!(
        "SELECT campaigns.id, campaigns.name, contact_lists.name AS list_name, campaigns.status, campaigns.total,
                campaigns.sent, campaigns.failed, campaigns.rate,
                (SELECT COUNT(*) FROM campaign_recipients
                 WHERE campaign_id = campaigns.id AND status IN ({queued}, {in_flight})) AS remaining,
                engagement.delivered, engagement.opened, engagement.clicked, engagement.unsubscribed
         FROM campaigns
         JOIN contact_lists ON contact_lists.id = campaigns.list_id
         CROSS JOIN LATERAL (
             SELECT COUNT(DISTINCT campaign_recipient_id) FILTER (WHERE event_type = 'delivery') AS delivered,
                    COUNT(DISTINCT campaign_recipient_id) FILTER (WHERE event_type = 'open') AS opened,
                    COUNT(DISTINCT campaign_recipient_id) FILTER (WHERE event_type = 'click') AS clicked,
                    COUNT(DISTINCT campaign_recipient_id) FILTER (WHERE event_type = 'subscription') AS unsubscribed
             FROM email_events WHERE campaign_id = campaigns.id
         ) engagement
         WHERE campaigns.workspace_id = {workspace_id} AND campaigns.status IN ({sending}, {paused})
           AND campaigns.started_at IS NOT NULL
         ORDER BY campaigns.started_at"
    )
    .select_as::<SendingNow>()
    .await
}

async fn inboxes(workspace: &Workspace) -> laravel::Result<Vec<InboxSummary>> {
    let workspace_id = workspace.id;

    db::query!(
        "SELECT inboxes.id, inboxes.name, inboxes.last_email_at IS NOT NULL AS receiving,
                COUNT(conversations.id) FILTER (WHERE conversations.status = 'open') AS open,
                COUNT(conversations.id) FILTER (WHERE conversations.status = 'open'
                                                  AND conversations.assignee_id IS NULL) AS unassigned,
                COUNT(conversations.id) FILTER (WHERE conversations.status = 'open'
                                                  AND conversations.priority = 'urgent') AS urgent,
                MIN(conversations.last_message_at) FILTER (WHERE conversations.status = 'open'
                                                             AND NOT conversations.last_from_us) AS oldest_waiting
         FROM inboxes
         LEFT JOIN conversations ON conversations.inbox_id = inboxes.id
         WHERE inboxes.workspace_id = {workspace_id}
         GROUP BY inboxes.id
         ORDER BY inboxes.name"
    )
    .select_as::<InboxSummary>()
    .await
}

async fn latest_events(workspace: &Workspace) -> laravel::Result<Vec<LatestEvent>> {
    let workspace_id = workspace.id;

    db::query!(
        "SELECT email_events.id, email_events.event_type, email_events.recipient, email_events.occurred_at,
                COALESCE(campaigns.name, messages.client_ref) AS email
         FROM email_events
         LEFT JOIN campaigns ON campaigns.id = email_events.campaign_id
         LEFT JOIN messages ON messages.id = email_events.message_id
         WHERE email_events.workspace_id = {workspace_id}
         ORDER BY email_events.occurred_at DESC
         LIMIT 4"
    )
    .select_as::<LatestEvent>()
    .await
}

async fn ai_drafts(workspace: &Workspace) -> laravel::Result<Vec<AiDraft>> {
    let (workspace_id, mcp) = (workspace.id, VersionSource::Mcp);

    db::query!(
        "SELECT templates.id, templates.name, COALESCE(oauth_clients.name, personal_access_tokens.name) AS app,
                jsonb_array_length(draft.lint::jsonb) AS issues
         FROM templates
         JOIN template_versions draft ON draft.id = templates.draft_version_id
         LEFT JOIN personal_access_tokens ON personal_access_tokens.id = draft.created_by_token
         LEFT JOIN oauth_clients ON oauth_clients.id = personal_access_tokens.oauth_client_id
         WHERE templates.workspace_id = {workspace_id} AND draft.source = {mcp}
           AND templates.approved_version_id IS DISTINCT FROM templates.draft_version_id
         ORDER BY draft.created_at DESC"
    )
    .select_as::<AiDraft>()
    .await
}

async fn wiring_problems(connection: &AwsConnection) -> laravel::Result<Vec<String>> {
    let failed = connection
        .regions()
        .filter(ConnectionRegion::wiring_status.eq(WiringStatus::Failed))
        .order_by(ConnectionRegion::region.asc())
        .get()
        .await?;

    Ok(failed
        .into_iter()
        .map(|region| format!("{}: {}", region.region, region.wiring_error.unwrap_or_default()))
        .collect())
}

impl From<ConnectionRegion> for RegionCard {
    fn from(region: ConnectionRegion) -> Self {
        Self {
            region: region.region,
            status: region.wiring_status,
            access: region.status,
            max_24h: region.max_24h,
            max_rate: region.max_rate,
            sent_24h: region.sent_24h,
            error: region.wiring_error,
        }
    }
}
