use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::str::Uuid;
use laravel::time::SignedDuration;
use serde::Serialize;

use crate::models::{
    AwsConnection, CampaignStatus, ConnectionRegion, DeliveryStatus, EmailEvent, Identity, RecipientStatus,
    RegionStatus, WiringStatus, Workspace, WorkspaceRegion, WorkspaceRegionStatus,
};

/// Event counts for the last 24 hours, and sends for the 24 hours before for the trend.
#[derive(Serialize, db::FromRow)]
struct Stats {
    sent: i64,
    sent_before: i64,
    delivered: i64,
    bounced: i64,
    complained: i64,
}

/// A campaign under way, for "Sending now".
#[derive(Serialize, db::FromRow)]
struct SendingNow {
    id: Uuid,
    name: String,
    status: CampaignStatus,
    total: i32,
    sent: i32,
    failed: i32,
    rate: f64,
    remaining: i64,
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
    let latest_events = workspace
        .email_events()
        .order_by(EmailEvent::occurred_at.desc())
        .limit(6)
        .get()
        .await?;

    Ok(inertia::render(
        "Dashboard",
        props! {
            connection,
            regions => regions.into_iter().filter_map(RegionCard::new).collect::<Vec<_>>(),
            problems,
            identities,
            stats => stats(&workspace).await?,
            failing_webhooks => failing_webhooks(&workspace).await?,
            sending => sending_now(&workspace).await?,
            latest_events,
        },
    ))
}

async fn sending_now(workspace: &Workspace) -> laravel::Result<Vec<SendingNow>> {
    let (workspace_id, sending, paused) = (workspace.id, CampaignStatus::Sending, CampaignStatus::Paused);
    let (queued, in_flight) = (RecipientStatus::Queued, RecipientStatus::Sending);

    db::query!(
        "SELECT campaigns.id, campaigns.name, campaigns.status, campaigns.total, campaigns.sent, campaigns.failed,
                campaigns.rate,
                (SELECT COUNT(*) FROM campaign_recipients
                 WHERE campaign_id = campaigns.id AND status IN ({queued}, {in_flight})) AS remaining
         FROM campaigns
         WHERE workspace_id = {workspace_id} AND status IN ({sending}, {paused}) AND started_at IS NOT NULL
         ORDER BY started_at"
    )
    .select_as::<SendingNow>()
    .await
}

async fn stats(workspace: &Workspace) -> laravel::Result<Stats> {
    let workspace_id = workspace.id;
    let day_ago = laravel::now().timestamp() - SignedDuration::from_hours(24);
    let two_days_ago = day_ago - SignedDuration::from_hours(24);

    db::query!(
        "SELECT
            COUNT(*) FILTER (WHERE event_type = 'send' AND occurred_at >= {day_ago}) AS sent,
            COUNT(*) FILTER (WHERE event_type = 'send' AND occurred_at < {day_ago}) AS sent_before,
            COUNT(*) FILTER (WHERE event_type = 'delivery' AND occurred_at >= {day_ago}) AS delivered,
            COUNT(*) FILTER (WHERE event_type = 'bounce' AND occurred_at >= {day_ago}) AS bounced,
            COUNT(*) FILTER (WHERE event_type = 'complaint' AND occurred_at >= {day_ago}) AS complained
         FROM email_events WHERE workspace_id = {workspace_id} AND occurred_at >= {two_days_ago}"
    )
    .select_one_as::<Stats>()
    .await?
    .ok_or_else(|| laravel::Error::msg("the stats query returned no row"))
}

#[derive(Serialize, db::FromRow)]
struct FailingWebhook {
    url: String,
    failed: i64,
}

/// Endpoints with deliveries that haven't gone through in the last day.
async fn failing_webhooks(workspace: &Workspace) -> laravel::Result<Vec<FailingWebhook>> {
    let (workspace_id, since) = (
        workspace.id,
        laravel::now().timestamp() - SignedDuration::from_hours(24),
    );
    let delivered = DeliveryStatus::Delivered;

    db::query!(
        "SELECT webhook_endpoints.url, COUNT(*) AS failed FROM webhook_deliveries
         JOIN webhook_endpoints ON webhook_endpoints.id = webhook_deliveries.endpoint_id
         WHERE webhook_deliveries.workspace_id = {workspace_id} AND webhook_deliveries.created_at >= {since}
           AND webhook_deliveries.status <> {delivered} AND webhook_deliveries.attempts > 0
           AND webhook_endpoints.enabled
         GROUP BY webhook_endpoints.url"
    )
    .select_as::<FailingWebhook>()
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
