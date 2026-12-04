pub mod decisions;

use laravel::inertia::{self, Page, props};
use serde_json::json;

use crate::models::{LimitRequest, LimitRequestStatus, PolicyParameter};

/// Requests waiting for a decision first, then the latest decided ones.
pub async fn index() -> laravel::Result<Page> {
    let pending = LimitRequest::query()
        .filter(LimitRequest::status.eq(LimitRequestStatus::Pending))
        .order_by(LimitRequest::created_at.asc())
        .with(LimitRequest::workspace)
        .get()
        .await?;
    let decided = LimitRequest::query()
        .filter(LimitRequest::status.ne(LimitRequestStatus::Pending))
        .order_by(LimitRequest::decided_at.desc())
        .limit(20)
        .with(LimitRequest::workspace)
        .get()
        .await?;
    let row = |request: LimitRequest| {
        json!({
            "id": request.id,
            "reference": request.reference(),
            "workspace": request.workspace.name.clone(),
            "region": request.region,
            "kind": request.kind,
            "current_quota": request.current_quota,
            "requested_quota": request.requested_quota,
            "use_case": request.use_case,
            "status": request.status,
            "decision_note": request.decision_note,
            "created_at": request.created_at,
            "decided_at": request.decided_at,
        })
    };

    Ok(inertia::render(
        "admin/LimitRequests",
        props! {
            pending => pending.into_iter().map(row).collect::<Vec<_>>(),
            decided => decided.into_iter().map(row).collect::<Vec<_>>(),
            max_without_review => PolicyParameter::current::<i32>("tenant.max_quota_without_review").await?,
        },
    ))
}
