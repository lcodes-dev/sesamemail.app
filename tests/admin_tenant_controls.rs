use app::http::handlers::admin::tenants::{self, pause, quotas, suspension};
use app::models::{PlatformRole, SendingStatus, User, Workspace, WorkspaceRegion};
use app::services::aws::{FakeAws, TenantSending};
use app::testing::tenant_region;
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::json;

async fn active_tenant() -> laravel::Result<(Workspace, WorkspaceRegion)> {
    let mut workspace = Workspace::factory().tenant().create().await?;
    update!(workspace {
        sending_status: SendingStatus::Active
    })
    .await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;

    Ok((workspace, region))
}

#[laravel::test]
async fn support_pauses_and_resumes_a_tenant_and_its_ses_tenant(app: Application) -> laravel::Result<()> {
    let (workspace, region) = active_tenant().await?;
    let support = User::factory().platform(PlatformRole::Support).create().await?;
    let fake = app.resolve::<FakeAws>().await;
    let tenant = region.ses_tenant_name.as_deref().unwrap();

    app.get(route!(tenants::show, &workspace)?)
        .acting_as(&support)
        .await
        .assert_inertia()
        .component("admin/tenants/Show")
        .has_count("regions", 1)
        .equals("can_operate", false);

    app.post(route!(pause::store, &workspace)?)
        .acting_as(&support)
        .json(json!({ "note": "Bounces are climbing; looking into it." }))
        .await
        .assert_redirect_to(route!(tenants::show, &workspace)?);

    let paused = Workspace::find_or_fail(workspace.id).await?;
    assert_eq!(paused.sending_status, SendingStatus::Paused);
    assert_eq!(
        paused.status_note.as_deref(),
        Some("Bounces are climbing; looking into it.")
    );
    assert_eq!(
        fake.tenant_status("eu-west-1", tenant).unwrap().customer,
        TenantSending::Disabled
    );

    app.delete(route!(pause::destroy, &workspace)?)
        .acting_as(&support)
        .await
        .assert_redirect();

    let resumed = Workspace::find_or_fail(workspace.id).await?;
    assert_eq!(resumed.sending_status, SendingStatus::Active);
    assert_eq!(resumed.status_note, None);
    assert_eq!(
        fake.tenant_status("eu-west-1", tenant).unwrap().customer,
        TenantSending::Reinstated
    );
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "tenant.status_changed", "actor_type": "platform_admin", "workspace_id": workspace.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn only_owners_suspend_and_change_quotas(app: Application) -> laravel::Result<()> {
    let (workspace, region) = active_tenant().await?;
    let support = User::factory().platform(PlatformRole::Support).create().await?;
    let owner = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(suspension::store, &workspace)?)
        .acting_as(&support)
        .json(json!({ "note": "Spam reports" }))
        .await
        .assert_forbidden();
    app.post(route!(quotas::store, &workspace)?)
        .acting_as(&support)
        .json(json!({ "region": "eu-west-1", "quota": 5000 }))
        .await
        .assert_forbidden();

    app.post(route!(suspension::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "note": "Spam reports" }))
        .await
        .assert_redirect();
    assert_eq!(
        Workspace::find_or_fail(workspace.id).await?.sending_status,
        SendingStatus::Suspended
    );

    app.post(route!(quotas::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "region": "eu-west-1", "quota": 5000 }))
        .await
        .assert_redirect();
    assert_eq!(WorkspaceRegion::find_or_fail(region.id).await?.daily_quota, Some(5000));

    Ok(())
}

#[laravel::test]
async fn a_quota_change_takes_a_tenant_out_of_the_sandbox(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().tenant().create().await?;
    tenant_region(&workspace, "eu-west-1").await?;
    let owner = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(quotas::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "region": "eu-west-1", "quota": 60_000 }))
        .await
        .assert_invalid(&["quota"]);
    app.post(route!(quotas::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "region": "eu-west-1", "quota": 2000 }))
        .await
        .assert_redirect();

    assert_eq!(
        Workspace::find_or_fail(workspace.id).await?.sending_status,
        SendingStatus::Active
    );

    Ok(())
}
