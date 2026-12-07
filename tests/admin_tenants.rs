use app::http::handlers::admin::tenants;
use app::mail::Invitation;
use app::models::{
    Membership, MembershipStatus, PlatformRole, Role, SendingStatus, User, Workspace, WorkspaceMode, WorkspaceRegion,
    WorkspaceRegionStatus,
};
use app::testing::tenant_region;
use app::workflows::ProvisionWorkspaceRegion;
use laravel::mail;
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

/// The serving connection, with an existing tenant in eu-west-1.
async fn serving() -> laravel::Result<()> {
    let existing = Workspace::factory().tenant().create().await?;
    tenant_region(&existing, "eu-west-1").await.map(drop)
}

#[laravel::test]
async fn owners_create_a_tenant_in_the_sandbox_and_invite_its_owner(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let mail = mail::fake();
    serving().await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(tenants::store)?)
        .acting_as(&admin)
        .json(json!({ "name": "Globex", "region": "eu-west-1", "owner_email": "Owner@Globex.com" }))
        .await
        .assert_redirect_to(route!(tenants::index)?);

    let workspace = Workspace::first_where(Workspace::name.eq("Globex")).await?.unwrap();
    assert_eq!(workspace.mode, WorkspaceMode::Tenant);
    assert_eq!(workspace.sending_status, SendingStatus::Sandbox);
    assert_eq!(workspace.home_region, "eu-west-1");
    let region = workspace.regions().first().await?.unwrap();
    assert_eq!(region.status, WorkspaceRegionStatus::Provisioning);
    assert_eq!(region.daily_quota, Some(200));
    workflows.assert_started_where::<ProvisionWorkspaceRegion>(|run| run.workspace_region_id == region.id);

    let owner = User::first_where(User::email.eq("owner@globex.com")).await?.unwrap();
    let membership = Membership::first_where(Membership::user_id.eq(owner.id))
        .await?
        .unwrap();
    assert_eq!(membership.role, Role::Owner);
    assert_eq!(membership.status, MembershipStatus::Invited);
    assert_eq!(mail.queued::<Invitation>().len(), 1);
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "tenant.created", "actor_type": "platform_admin", "workspace_id": workspace.id }),
    )
    .await;

    app.get(route!(tenants::index)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("admin/tenants/Index")
        .has_count("tenants", 2)
        .equals("production_regions", json!(["eu-west-1"]));

    Ok(())
}

#[laravel::test]
async fn tenants_need_a_serving_account(app: Application) -> laravel::Result<()> {
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(tenants::store)?)
        .acting_as(&admin)
        .json(json!({ "name": "Globex", "region": "eu-west-1", "owner_email": "owner@globex.com" }))
        .await
        .assert_invalid(&["region"]);

    assert!(!WorkspaceRegion::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn tenants_only_go_to_regions_the_account_serves(app: Application) -> laravel::Result<()> {
    serving().await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(tenants::store)?)
        .acting_as(&admin)
        .json(json!({ "name": "Globex", "region": "ap-south-1", "owner_email": "owner@globex.com" }))
        .await
        .assert_invalid(&["region"]);

    Ok(())
}

#[laravel::test]
async fn support_staff_cannot_create_tenants(app: Application) -> laravel::Result<()> {
    serving().await?;
    let support = User::factory().platform(PlatformRole::Support).create().await?;

    app.get(route!(tenants::index)?)
        .acting_as(&support)
        .await
        .assert_inertia()
        .equals("can_operate", false);
    app.post(route!(tenants::store)?)
        .acting_as(&support)
        .json(json!({ "name": "Globex", "region": "eu-west-1", "owner_email": "owner@globex.com" }))
        .await
        .assert_forbidden();

    Ok(())
}
