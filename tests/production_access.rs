use app::http::handlers::{production_access_requests, regions};
use app::models::{AwsConnection, ConnectionRegion, Membership, RegionStatus, Role, User, Workspace};
use app::services::aws::{FakeAws, MailType, ProductionAccessRequest, ReviewStatus};
use app::testing::{fast_control_plane, sending_region};
use app::workflows::{ConnectAws, RequestProductionAccess};
use laravel::Application;
use laravel::model::update;
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

async fn member(role: Role) -> laravel::Result<(User, Workspace, ConnectionRegion)> {
    let (user, workspace) = app::testing::member(role).await?;
    let mut region = sending_region(&workspace, "us-east-1")
        .await?
        .connection_region()
        .first_or_fail()
        .await?;
    update!(region {
        status: RegionStatus::Sandbox
    })
    .await?;

    Ok((user, workspace, region))
}

fn request(website_url: &str) -> serde_json::Value {
    json!({
        "region": "us-east-1",
        "mail_type": "transactional",
        "website_url": website_url,
        "use_case": "Receipts and password resets for customers who signed up on acme.io, about 2,000 a day.",
        "contacts": ["ops@acme.io"],
        "follows_aws_policy": true,
        "handles_bounces": true,
    })
}

async fn requested(website_url: &str) -> laravel::Result<(ConnectionRegion, RequestProductionAccess)> {
    fast_control_plane().await?;
    let (_, _, mut region) = member(Role::Owner).await?;
    update!(region {
        status: RegionStatus::Review
    })
    .await?;
    let connection = region.aws_connection().first_or_fail().await?;

    let run = RequestProductionAccess {
        connection_region_id: region.id,
        credential_version: connection.credential_version,
        request: Some(ProductionAccessRequest {
            mail_type: MailType::Transactional,
            website_url: website_url.to_owned(),
            use_case: "Receipts".to_owned(),
            contacts: Vec::new(),
        }),
    };

    Ok((region, run))
}

#[laravel::test]
async fn developers_request_production_access(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, region) = member(Role::Developer).await?;

    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(request("https://acme.io"))
        .await
        .assert_redirect();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Review);
    assert_eq!(region.pa_mail_type, Some(MailType::Transactional));
    assert_eq!(region.pa_review_status, Some(ReviewStatus::Pending));
    assert!(region.pa_requested_at.is_some());
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "production_access.requested", "workspace_id": workspace.id }),
    )
    .await;
    workflows.assert_started_where::<RequestProductionAccess>(|run| {
        run.connection_region_id == region.id
            && run
                .request
                .as_ref()
                .is_some_and(|request| request.contacts == ["ops@acme.io"])
    });

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_request_production_access(app: Application) -> laravel::Result<()> {
    let (user, workspace, _) = member(Role::Viewer).await?;

    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(request("https://acme.io"))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn members_see_each_region_and_what_they_may_do(app: Application) -> laravel::Result<()> {
    let (user, workspace, _) = member(Role::Viewer).await?;

    app.get(route!(regions::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("regions/Index")
        .equals("can_request", false)
        .equals("can_manage", false)
        .first("regions", |region| {
            region.equals("region", "us-east-1").equals("status", "sandbox").etc()
        });

    Ok(())
}

#[laravel::test]
async fn tenant_workspaces_have_no_regions_page(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().tenant().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(regions::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn a_request_needs_a_real_use_case_and_both_acknowledgements(app: Application) -> laravel::Result<()> {
    let (user, workspace, _) = member(Role::Owner).await?;

    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "region": "us-east-1",
            "mail_type": "transactional",
            "website_url": "acme",
            "use_case": "Emails.",
            "contacts": ["not an email"],
            "follows_aws_policy": false,
            "handles_bounces": false,
        }))
        .await
        .assert_invalid(&[
            "website_url",
            "use_case",
            "contacts.0",
            "follows_aws_policy",
            "handles_bounces",
        ]);

    Ok(())
}

#[laravel::test]
async fn only_sandbox_regions_can_be_requested(app: Application) -> laravel::Result<()> {
    let (user, workspace, mut region) = member(Role::Owner).await?;
    update!(region {
        status: RegionStatus::Production
    })
    .await?;

    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(request("https://acme.io"))
        .await
        .assert_invalid(&["region"]);

    let mut unknown = request("https://acme.io");
    unknown["region"] = json!("ap-south-1");
    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(unknown)
        .await
        .assert_invalid(&["region"]);

    Ok(())
}

#[laravel::test]
async fn the_region_moves_to_production_once_aws_grants_access(app: Application) -> laravel::Result<()> {
    let (region, request) = requested("https://acme.io").await?;

    let run = app.workflow(request).await;
    run.assert_sleeping();
    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("ses:PutAccountDetails"), 1);

    app.travel(61.seconds());
    run.advance().await.assert_completed();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Production);
    assert_eq!(region.pa_review_status, Some(ReviewStatus::Granted));
    assert!(region.pa_case_id.is_some());
    assert_eq!(region.max_24h, 50_000.0);

    Ok(())
}

#[laravel::test]
async fn a_denied_request_returns_the_region_to_the_sandbox(app: Application) -> laravel::Result<()> {
    let (region, request) = requested("https://fail.example").await?;

    let run = app.workflow(request).await;
    app.travel(61.seconds());
    run.advance().await.assert_completed();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Sandbox);
    assert_eq!(region.pa_review_status, Some(ReviewStatus::Denied));
    assert_eq!(region.max_24h, 200.0);

    Ok(())
}

#[laravel::test]
async fn a_request_aws_refuses_returns_the_region_to_the_sandbox(app: Application) -> laravel::Result<()> {
    let (region, request) = requested("https://acme.io").await?;
    app.resolve::<FakeAws>().await.deny("ses:PutAccountDetails");

    app.workflow(request).await.assert_failed();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Sandbox);
    assert_eq!(region.pa_review_status, Some(ReviewStatus::Failed));

    Ok(())
}

#[laravel::test]
async fn a_denied_region_can_be_requested_again(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, mut region) = member(Role::Owner).await?;
    update!(region {
        pa_review_status: Some(ReviewStatus::Denied),
    })
    .await?;

    app.post(route!(production_access_requests::store, &workspace)?)
        .acting_as(&user)
        .json(request("https://acme.io"))
        .await
        .assert_redirect();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Review);
    assert_eq!(region.pa_review_status, Some(ReviewStatus::Pending));
    workflows.assert_started_where::<RequestProductionAccess>(|run| run.connection_region_id == region.id);

    Ok(())
}

#[laravel::test]
async fn new_credentials_leave_an_open_review_alone(app: Application) -> laravel::Result<()> {
    let (region, request) = requested("https://acme.io").await?;
    let run = app.workflow(request).await;
    let mut connection = region.aws_connection().first_or_fail().await?;
    let version = connection.credential_version + 1;
    update!(connection {
        credential_version: version
    })
    .await?;

    app.travel(61.seconds());
    run.advance().await.assert_failed();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.status, RegionStatus::Review);

    Ok(())
}

#[laravel::test]
async fn connecting_watches_a_review_that_is_already_open(app: Application) -> laravel::Result<()> {
    let (region, request) = requested("https://acme.io").await?;
    app.workflow(request).await.assert_sleeping();
    let workflows = workflow::fake();
    let connection = AwsConnection::find_or_fail(region.aws_connection_id).await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions: vec!["us-east-1".to_owned()],
    })
    .await
    .assert_completed();

    assert_eq!(
        ConnectionRegion::find_or_fail(region.id).await?.status,
        RegionStatus::Review
    );
    workflows.assert_started_where::<RequestProductionAccess>(|run| {
        run.connection_region_id == region.id && run.request.is_none()
    });

    Ok(())
}
