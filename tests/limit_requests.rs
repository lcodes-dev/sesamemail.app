use app::http::handlers::admin::limit_requests::{self as admin_requests, decisions};
use app::http::handlers::{limit_requests, sending_limits};
use app::models::{
    LimitRequest, LimitRequestKind, LimitRequestStatus, PlatformRole, Role, SendingStatus, User, Workspace,
    WorkspaceMode, WorkspaceRegion,
};
use app::testing::{member, tenant_region};
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::json;

const USE_CASE: &str = "Order receipts and shipping updates for customers of our online shop.";

async fn tenant(role: Role, status: SendingStatus) -> laravel::Result<(User, Workspace, WorkspaceRegion)> {
    let (user, mut workspace) = member(role).await?;
    update!(workspace {
        mode: WorkspaceMode::Tenant,
        sending_status: status,
    })
    .await?;
    let mut region = tenant_region(&workspace, "eu-west-1").await?;
    update!(region { daily_quota: Some(200) }).await?;

    Ok((user, workspace, region))
}

async fn ask(app: &Application, user: &User, workspace: &Workspace, quota: i32) -> laravel::testing::TestResponse {
    app.post(route!(limit_requests::store, workspace).unwrap())
        .acting_as(user)
        .json(json!({ "region": "eu-west-1", "requested_quota": quota, "use_case": USE_CASE }))
        .await
}

#[laravel::test]
async fn leaving_the_sandbox_waits_for_a_person(app: Application) -> laravel::Result<()> {
    let (user, workspace, region) = tenant(Role::Owner, SendingStatus::Sandbox).await?;

    ask(&app, &user, &workspace, 1000).await.assert_redirect();

    let request = LimitRequest::first_where(LimitRequest::workspace_id.eq(workspace.id))
        .await?
        .unwrap();
    assert_eq!(request.kind, LimitRequestKind::LeaveSandbox);
    assert_eq!(request.status, LimitRequestStatus::Pending);
    assert_eq!(request.current_quota, 200);
    assert_eq!(WorkspaceRegion::find_or_fail(region.id).await?.daily_quota, Some(200));

    app.get(route!(sending_limits::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("sending_limits/Show")
        .equals("requests.0.status", "pending")
        .equals("can_request", true);

    ask(&app, &user, &workspace, 2000).await.assert_invalid(&["region"]);

    Ok(())
}

#[laravel::test]
async fn small_increases_are_approved_at_once(app: Application) -> laravel::Result<()> {
    let (user, workspace, region) = tenant(Role::Admin, SendingStatus::Active).await?;

    ask(&app, &user, &workspace, 5000).await.assert_redirect();

    let request = LimitRequest::first_where(LimitRequest::workspace_id.eq(workspace.id))
        .await?
        .unwrap();
    assert_eq!(request.status, LimitRequestStatus::Approved);
    assert_eq!(request.decided_by, None);
    assert_eq!(WorkspaceRegion::find_or_fail(region.id).await?.daily_quota, Some(5000));

    ask(&app, &user, &workspace, 20_000).await.assert_redirect();
    let large = LimitRequest::first_where(LimitRequest::requested_quota.eq(20_000))
        .await?
        .unwrap();
    assert_eq!(large.status, LimitRequestStatus::Pending);

    Ok(())
}

#[laravel::test]
async fn only_owners_and_admins_of_tenants_ask(app: Application) -> laravel::Result<()> {
    let (developer, workspace, _) = tenant(Role::Developer, SendingStatus::Active).await?;
    ask(&app, &developer, &workspace, 5000).await.assert_forbidden();

    let (owner, byo) = member(Role::Owner).await?;
    ask(&app, &owner, &byo, 5000).await.assert_not_found();
    app.get(route!(sending_limits::show, &byo)?)
        .acting_as(&owner)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn support_approves_a_request_and_the_tenant_leaves_the_sandbox(app: Application) -> laravel::Result<()> {
    let (user, workspace, region) = tenant(Role::Owner, SendingStatus::Sandbox).await?;
    ask(&app, &user, &workspace, 1000).await.assert_redirect();
    let request = LimitRequest::first_where(LimitRequest::workspace_id.eq(workspace.id))
        .await?
        .unwrap();
    let support = User::factory().platform(PlatformRole::Support).create().await?;

    app.get(route!(admin_requests::index)?)
        .acting_as(&support)
        .await
        .assert_inertia()
        .has_count("pending", 1);
    app.post(route!(decisions::store, &request)?)
        .acting_as(&support)
        .json(json!({ "approve": true, "quota": 800 }))
        .await
        .assert_redirect();

    let request = LimitRequest::find_or_fail(request.id).await?;
    assert_eq!(request.status, LimitRequestStatus::Approved);
    assert_eq!(request.decided_by, Some(support.id));
    assert_eq!(WorkspaceRegion::find_or_fail(region.id).await?.daily_quota, Some(800));
    assert_eq!(
        Workspace::find_or_fail(workspace.id).await?.sending_status,
        SendingStatus::Active
    );
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "limit_request.decided", "actor_type": "platform_admin", "actor_id": support.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn approvals_stay_within_what_the_account_sends(app: Application) -> laravel::Result<()> {
    let (user, workspace, region) = tenant(Role::Owner, SendingStatus::Sandbox).await?;
    ask(&app, &user, &workspace, 1000).await.assert_redirect();
    let request = LimitRequest::first_where(LimitRequest::workspace_id.eq(workspace.id))
        .await?
        .unwrap();
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(decisions::store, &request)?)
        .acting_as(&admin)
        .json(json!({ "approve": true, "quota": 60_000 }))
        .await
        .assert_invalid(&["quota"]);

    assert_eq!(
        LimitRequest::find_or_fail(request.id).await?.status,
        LimitRequestStatus::Pending
    );
    assert_eq!(WorkspaceRegion::find_or_fail(region.id).await?.daily_quota, Some(200));

    Ok(())
}

#[laravel::test]
async fn a_denial_says_why(app: Application) -> laravel::Result<()> {
    let (user, workspace, _) = tenant(Role::Owner, SendingStatus::Sandbox).await?;
    ask(&app, &user, &workspace, 1000).await.assert_redirect();
    let request = LimitRequest::first_where(LimitRequest::workspace_id.eq(workspace.id))
        .await?
        .unwrap();
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.post(route!(decisions::store, &request)?)
        .acting_as(&admin)
        .json(json!({ "approve": false }))
        .await
        .assert_invalid(&["note"]);
    app.post(route!(decisions::store, &request)?)
        .acting_as(&admin)
        .json(json!({ "approve": false, "note": "Tell us how people opt in." }))
        .await
        .assert_redirect();

    let request = LimitRequest::find_or_fail(request.id).await?;
    assert_eq!(request.status, LimitRequestStatus::Denied);
    assert_eq!(request.decision_note.as_deref(), Some("Tell us how people opt in."));
    assert_eq!(
        Workspace::find_or_fail(workspace.id).await?.sending_status,
        SendingStatus::Sandbox
    );

    Ok(())
}
