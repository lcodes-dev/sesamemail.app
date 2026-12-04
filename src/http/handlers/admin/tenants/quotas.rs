use laravel::inertia;
use laravel::prelude::*;

use crate::actions::tenants;
use crate::http::handlers::admin::tenants as tenant_pages;
use crate::models::{ActorType, Audit, PlatformPolicy, User, Workspace, WorkspaceRegion};

#[laravel::input]
#[validate(authorize(PlatformPolicy::operate))]
pub struct Quota {
    #[validate(required)]
    region: String,
    #[validate(required, min_value(1))]
    quota: i32,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut workspace: Workspace,
    Valid(form): Valid<Quota>,
) -> laravel::Result<Redirect> {
    let mut region = workspace
        .regions()
        .filter(WorkspaceRegion::region.eq(&form.region))
        .first_or_fail()
        .await?;

    tenants::set_quota(&mut workspace, &mut region, form.quota).await?;
    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("workspace_region", region.id.to_string())),
        summary: serde_json::json!({ "region": form.region, "quota": form.quota }),
        ..Audit::new((ActorType::PlatformAdmin, Some(user.id)), "tenant.quota_changed")
    }
    .record()
    .await?;
    inertia::flash(
        "toast",
        format!(
            "{} can now send {} a day in {}.",
            workspace.name, form.quota, form.region
        ),
    )?;

    Ok(redirect!(tenant_pages::show, &workspace))
}
