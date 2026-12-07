use laravel::container::Inject;
use laravel::inertia::{self, Page, props};
use laravel::time::SignedDuration;
use serde_json::json;

use crate::ingest;
use crate::models::{AwsConnection, EmailEvent, LimitRequest, LimitRequestStatus, Workspace};
use crate::services::aws::EventQueue;

/// Sending across every tenant, and what needs a platform admin: noisy tenants, limit requests and ingest.
pub async fn show(queue: Inject<dyn EventQueue>) -> laravel::Result<Page> {
    let pending = LimitRequest::query()
        .filter(LimitRequest::status.eq(LimitRequestStatus::Pending))
        .order_by(LimitRequest::created_at.asc())
        .with(LimitRequest::workspace)
        .get()
        .await?;
    let hour_ago = laravel::now().timestamp() - SignedDuration::from_hours(1);

    Ok(inertia::render(
        "admin/Overview",
        props! {
            account => AwsConnection::serving().await?.map(|connection| connection.account_id),
            stats => EmailEvent::stats(None).await?,
            tenants => Workspace::tenant_traffic().await?,
            limit_requests => pending.iter().map(|request| json!({
                "workspace": request.workspace.name,
                "requested_quota": request.requested_quota,
                "created_at": request.created_at,
            })).collect::<Vec<_>>(),
            ingest => ingest::health(&*queue).await?,
            events_last_hour => EmailEvent::query().filter(EmailEvent::received_at.gt(hour_ago)).count().await?,
        },
    ))
}
