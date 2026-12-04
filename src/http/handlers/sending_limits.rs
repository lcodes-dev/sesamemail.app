use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::json;

use crate::models::{LimitRequest, LimitRequestPolicy, PolicyParameter, User, Workspace, WorkspaceMode};

/// A tenant's quota per region, what it used in the last day, and its requests for more.
pub async fn show(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    if workspace.mode != WorkspaceMode::Tenant {
        laravel::abort!(404);
    }

    let mut regions = Vec::new();
    for region in workspace.regions().get().await? {
        let connection_region = region.connection_region().first_or_fail().await?;
        regions.push(json!({
            "region": region.region,
            "status": region.status,
            "daily_quota": region.daily_quota,
            "sent_24h": region.sent_24h().await?,
            "max_rate": region.max_rate.unwrap_or(connection_region.max_rate),
        }));
    }
    let requests: Vec<_> = workspace
        .limit_requests()
        .order_by(LimitRequest::created_at.desc())
        .get()
        .await?
        .into_iter()
        .map(|request| {
            json!({
                "id": request.id,
                "reference": request.reference(),
                "region": request.region,
                "kind": request.kind,
                "current_quota": request.current_quota,
                "requested_quota": request.requested_quota,
                "status": request.status,
                "decision_note": request.decision_note,
                "created_at": request.created_at,
                "decided_at": request.decided_at,
            })
        })
        .collect();

    Ok(inertia::render(
        "sending_limits/Show",
        props! {
            sending_status => workspace.sending_status,
            status_note => workspace.status_note.clone(),
            regions,
            requests,
            max_without_review => PolicyParameter::current::<i32>("tenant.max_quota_without_review").await?,
            can_request => user.can(LimitRequestPolicy::create, &workspace).await?,
        },
    ))
}
