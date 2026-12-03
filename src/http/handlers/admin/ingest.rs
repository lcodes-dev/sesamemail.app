use laravel::container::Inject;
use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::time::SignedDuration;
use serde::Serialize;
use serde_json::{Value, json};

use crate::models::{AwsConnection, ConnectionRegion};
use crate::services::aws::{EventQueue, Target};

#[derive(Serialize, db::FromRow)]
struct DroppedEvents {
    reason: String,
    count: i64,
}

/// How SES events are flowing in, per region: last event, backlog and dead letters.
pub async fn show(queue: Inject<dyn EventQueue>) -> laravel::Result<Page> {
    let mut regions = Vec::new();
    for connection in AwsConnection::query().with(AwsConnection::workspace).get().await? {
        for region in connection.sorted_regions().await? {
            regions.push(row(&*queue, &connection, region).await);
        }
    }
    let since = laravel::time::today() - SignedDuration::from_hours(7 * 24);
    let drops =
        db::query!("SELECT reason, SUM(count)::bigint AS count FROM ingest_drops WHERE day >= {since} GROUP BY reason")
            .select_as::<DroppedEvents>()
            .await?;

    Ok(inertia::render("admin/Ingest", props! { regions, drops }))
}

async fn row(queue: &dyn EventQueue, connection: &AwsConnection, region: ConnectionRegion) -> Value {
    let target = Target {
        connection: connection.id,
        region: region.region.clone(),
    };
    let depth = async |url: Option<String>| match url {
        Some(url) => queue.depth(&target, &url).await.ok(),
        None => None,
    };
    let dead_letters = region.queue_url.as_ref().map(|url| format!("{url}-dlq"));

    json!({
        "id": region.id,
        "workspace": connection.workspace.try_loaded().and_then(Option::as_ref).map(|workspace| workspace.name.clone()),
        "account_id": connection.account_id,
        "connection_status": connection.status,
        "region": region.region,
        "wiring_status": region.wiring_status,
        "last_event_at": region.last_event_at,
        "backlog": depth(region.queue_url.clone()).await,
        "dead_letters": depth(dead_letters).await,
    })
}
