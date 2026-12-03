use laravel::inertia::{self, Page, props};
use serde_json::json;

use crate::models::{Workspace, WorkspaceMode, WorkspaceRegion, WorkspaceRegionStatus};

pub async fn show(workspace: Workspace) -> laravel::Result<Page> {
    if workspace.mode != WorkspaceMode::Byo {
        return Err(laravel::abort(404));
    }

    let regions = workspace
        .regions()
        .filter(WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active))
        .order_by(WorkspaceRegion::region.asc())
        .get()
        .await?
        .into_iter()
        .map(|region| {
            json!({
                "region": region.region,
                "smtp_host": format!("email-smtp.{}.amazonaws.com", region.region),
                "configuration_set": region.config_set,
            })
        })
        .collect::<Vec<_>>();

    Ok(inertia::render("direct_sending/Show", props! { regions }))
}
