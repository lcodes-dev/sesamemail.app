use app::http::handlers::admin::impersonation as leave;
use app::http::handlers::admin::tenants::{self, impersonation};
use app::http::handlers::{dashboard, limit_requests};
use app::models::{PlatformRole, User, Workspace};
use app::testing::tenant_region;
use laravel::testing::prelude::*;
use serde_json::json;

const USE_CASE: &str = "Password resets and receipts for our customers, sent only to people who signed up.";

#[laravel::test]
async fn an_owner_opens_a_tenant_and_every_change_is_theirs(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().tenant().create().await?;
    tenant_region(&workspace, "eu-west-1").await?;
    let owner = User::factory().platform(PlatformRole::Owner).create().await?;
    let opened = json!({ "impersonating": workspace.id });

    app.post(route!(impersonation::store, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_redirect_to(route!(dashboard::show, &workspace)?)
        .assert_session_has("impersonating", workspace.id);

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .with_session(opened.clone())
        .await
        .assert_inertia()
        .equals("workspace.role", "admin")
        .equals("workspace.impersonating", true);

    app.post(route!(limit_requests::store, &workspace)?)
        .acting_as(&owner)
        .with_session(opened.clone())
        .json(json!({ "region": "eu-west-1", "requested_quota": 1000, "use_case": USE_CASE }))
        .await
        .assert_redirect();

    app.assert_database_has(
        "audit_logs",
        json!({ "action": "limit_request.created", "actor_type": "platform_admin", "actor_id": owner.id }),
    )
    .await;
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "impersonation.write", "actor_id": owner.id, "workspace_id": workspace.id }),
    )
    .await;

    app.delete(route!(leave::destroy)?)
        .acting_as(&owner)
        .with_session(opened)
        .await
        .assert_redirect_to(route!(tenants::show, &workspace)?)
        .assert_session_missing("impersonating");
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "impersonation.ended", "actor_id": owner.id, "workspace_id": workspace.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn support_staff_can_only_look(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().tenant().create().await?;
    tenant_region(&workspace, "eu-west-1").await?;
    let support = User::factory().platform(PlatformRole::Support).create().await?;
    let opened = json!({ "impersonating": workspace.id });

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&support)
        .with_session(opened.clone())
        .await
        .assert_inertia()
        .equals("workspace.role", "viewer");

    app.post(route!(limit_requests::store, &workspace)?)
        .acting_as(&support)
        .with_session(opened)
        .json(json!({ "region": "eu-west-1", "requested_quota": 1000, "use_case": USE_CASE }))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn only_platform_staff_get_in_and_only_to_tenants(app: Application) -> laravel::Result<()> {
    let tenant = Workspace::factory().tenant().create().await?;
    let byo = Workspace::factory().create().await?;
    let owner = User::factory().platform(PlatformRole::Owner).create().await?;
    let stranger = User::factory().create().await?;

    app.get(route!(dashboard::show, &tenant)?)
        .acting_as(&stranger)
        .with_session(json!({ "impersonating": tenant.id }))
        .await
        .assert_not_found();

    app.post(route!(impersonation::store, &byo)?)
        .acting_as(&owner)
        .await
        .assert_not_found();

    Ok(())
}
