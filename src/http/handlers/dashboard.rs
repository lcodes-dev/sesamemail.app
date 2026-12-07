use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use serde::Serialize;

use crate::models::{
    ApiKey, AwsConnection, CampaignStatus, ConnectionRegion, EndpointHealth, EventType, Identity, RecipientStatus,
    RegionStatus, VersionSource, Webhook, WiringStatus, Workspace, WorkspaceRegion, WorkspaceRegionStatus,
};

/// One metric over the last 24 hours: its total, the total the day before, and an hourly series, oldest first.
#[derive(Serialize)]
struct Metric {
    total: i64,
    before: i64,
    hourly: Vec<i64>,
}

impl Default for Metric {
    fn default() -> Self {
        Self {
            total: 0,
            before: 0,
            hourly: vec![0; 24],
        }
    }
}

#[derive(Default, Serialize)]
struct Stats {
    sent: Metric,
    delivered: Metric,
    bounced: Metric,
    complained: Metric,
}

#[derive(db::FromRow)]
struct HourCount {
    event_type: EventType,
    hours_ago: i32,
    count: i64,
}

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

#[derive(Serialize)]
struct RegionCard {
    region: String,
    status: WorkspaceRegionStatus,
    access: RegionStatus,
    max_24h: f64,
    max_rate: f64,
    sent_24h: f64,
    error: Option<String>,
}

pub async fn show(workspace: Workspace) -> laravel::Result<Page> {
    let connection = AwsConnection::of_workspace(&workspace).await?;
    let problems = match &connection {
        Some(connection) => wiring_problems(connection).await?,
        None => Vec::new(),
    };
    let regions = workspace
        .regions()
        .with(WorkspaceRegion::connection_region)
        .order_by(WorkspaceRegion::region.asc())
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

    Ok(inertia::render(
        "Dashboard",
        props! {
            connection,
            regions => regions.into_iter().filter_map(RegionCard::new).collect::<Vec<_>>(),
            problems,
            identities,
            stats => stats(&workspace).await?,
            failing_webhooks,
            sending => sending_now(&workspace).await?,
            latest_events => latest_events(&workspace).await?,
            ai_drafts => ai_drafts(&workspace).await?,
            first_run => !workspace.email_events().exists().await?,
            has_templates => workspace.templates().exists().await?,
            has_keys => workspace.api_keys().filter(ApiKey::revoked_at.is_null()).exists().await?,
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

async fn stats(workspace: &Workspace) -> laravel::Result<Stats> {
    let workspace_id = workspace.id;
    let now = laravel::now().timestamp();
    let since = now - SignedDuration::from_hours(48);

    let counts = db::query!(
        "SELECT event_type, FLOOR(EXTRACT(EPOCH FROM ({now} - occurred_at)) / 3600)::int AS hours_ago,
                COUNT(*) AS count
         FROM email_events
         WHERE workspace_id = {workspace_id} AND occurred_at > {since}
           AND event_type IN ('send', 'delivery', 'bounce', 'complaint')
         GROUP BY 1, 2"
    )
    .select_as::<HourCount>()
    .await?;

    let mut stats = Stats::default();
    for HourCount {
        event_type,
        hours_ago,
        count,
    } in counts
    {
        let metric = match event_type {
            EventType::Send => &mut stats.sent,
            EventType::Delivery => &mut stats.delivered,
            EventType::Bounce => &mut stats.bounced,
            _ => &mut stats.complained,
        };
        match usize::try_from(hours_ago) {
            Ok(hour @ 0..24) => {
                metric.total += count;
                metric.hourly[23 - hour] += count;
            }
            _ => metric.before += count,
        }
    }

    Ok(stats)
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

impl RegionCard {
    fn new(region: WorkspaceRegion) -> Option<Self> {
        let account: &ConnectionRegion = region.connection_region.try_loaded()?;
        let (max_24h, max_rate) = (
            region.daily_quota.map_or(account.max_24h, f64::from),
            region.max_rate.unwrap_or(account.max_rate),
        );

        Some(Self {
            access: account.status,
            sent_24h: account.sent_24h,
            region: region.region,
            status: region.status,
            error: region.provision_error,
            max_24h,
            max_rate,
        })
    }
}
