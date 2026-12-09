use app::http::handlers::dashboard;
use app::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, Conversation, ConversationStatus, IdentityKind, Inbox,
    Membership, Priority, RegionStatus, Role, User, WiringStatus, Workspace,
};
use laravel::model::create;
use laravel::testing::prelude::*;

#[laravel::test]
async fn members_see_their_workspace_dashboard(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Dashboard")
        .equals("workspace.slug", workspace.slug.as_str())
        .equals("workspace.role", "developer")
        .equals("first_run", true)
        .has_count("ai_drafts", 0)
        .has_count("workspaces", 1);

    Ok(())
}

#[laravel::test]
async fn other_workspaces_are_not_found(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    Membership::factory().for_(Membership::user, &user).create().await?;
    let other = Workspace::factory().create().await?;

    app.get(route!(dashboard::show, &other)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn pending_invitations_do_not_grant_access(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .invited()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn guests_cannot_open_a_workspace(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().create().await?;

    app.get(route!(dashboard::show, &workspace)?)
        .header("accept", "application/json")
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn users_without_a_workspace_are_told_so(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("NoWorkspace");

    Ok(())
}

#[laravel::test]
async fn home_opens_the_first_workspace_by_name(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    for name in ["Zeta", "Acme"] {
        let workspace = create!(Workspace::factory() { name: name }).await?;
        Membership::factory()
            .for_(Membership::user, &user)
            .for_(Membership::workspace, &workspace)
            .create()
            .await?;
    }
    let acme = Workspace::first_where(Workspace::name.eq("Acme")).await?.unwrap();

    app.get("/")
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(dashboard::show, &acme)?);

    Ok(())
}

#[laravel::test]
async fn connected_workspaces_see_a_card_per_region(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;
    let connection = create!(AwsConnection::factory() {
        workspace_id: workspace.id,
        status: ConnectionStatus::Ready,
    })
    .await?;
    create!(ConnectionRegion {
        aws_connection_id: connection.id,
        workspace_id: workspace.id,
        region: "eu-west-1",
        status: RegionStatus::Production,
        wiring_status: WiringStatus::Ready,
        max_24h: 50_000.0,
        max_rate: 14.0,
    })
    .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("connection.status", "ready")
        .has_count("regions", 1)
        .first("regions", |region| {
            region
                .equals("region", "eu-west-1")
                .equals("status", "ready")
                .equals("access", "production")
                .equals("max_24h", 50_000.0)
                .etc()
        });

    Ok(())
}

#[laravel::test]
async fn failed_wiring_is_reported_on_the_dashboard(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;
    let connection = create!(AwsConnection::factory() {
        workspace_id: workspace.id,
        status: ConnectionStatus::Ready,
    })
    .await?;
    create!(ConnectionRegion {
        aws_connection_id: connection.id,
        workspace_id: workspace.id,
        region: "eu-west-1",
        status: RegionStatus::Sandbox,
        wiring_status: WiringStatus::Failed,
        wiring_error: Some("access denied — add sns:CreateTopic to the IAM policy"),
    })
    .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("regions", 1)
        .equals("regions.0.status", "failed")
        .equals(
            "problems",
            serde_json::json!(["eu-west-1: access denied — add sns:CreateTopic to the IAM policy"]),
        );

    Ok(())
}

#[laravel::test]
async fn the_dashboard_lists_senders_so_unverified_ones_need_attention(app: Application) -> laravel::Result<()> {
    let (user, workspace) = app::testing::member(Role::Owner).await?;
    let region = app::testing::sending_region(&workspace, "eu-west-1").await?;
    app::testing::identity(&region, IdentityKind::Email, "hello@acme.io").await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("identities", 1)
        .equals("workspace.unverified_senders", 1)
        .first("identities", |identity| {
            identity
                .equals("name", "hello@acme.io")
                .equals("kind", "email")
                .equals("status", "pending")
                .etc()
        });

    Ok(())
}

#[laravel::test]
async fn the_dashboard_counts_the_last_days_events(app: Application) -> laravel::Result<()> {
    let (user, workspace) = app::testing::member(Role::Owner).await?;
    let region = app::testing::sending_region(&workspace, "eu-west-1").await?;
    let mut domain = app::testing::identity(&region, IdentityKind::Domain, "acme.io").await?;
    laravel::model::update!(domain {
        status: app::models::IdentityStatus::Verified
    })
    .await?;
    let (_, key) = app::models::ApiKey::issue(&workspace, "App", &user).await?;
    for to in ["a@example.com", "bounce@example.com"] {
        app.post("/v1/send")
            .token(&key)
            .json(serde_json::json!({ "from": "hello@acme.io", "to": [to], "subject": "Hi", "text": "Hello" }))
            .await
            .assert_status(202);
    }
    app.tick("ses.ingest").await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("first_run", false)
        .equals("stats.sent.total", 2)
        .equals("stats.sent.before", 0)
        .equals("stats.delivered.total", 1)
        .equals("stats.bounced.total", 1)
        .has_count("stats.sent.hourly", 24)
        .has_count("latest_events", 4);

    Ok(())
}

#[laravel::test]
async fn the_overview_sums_up_each_inbox(app: Application) -> laravel::Result<()> {
    let (user, workspace) = app::testing::member(Role::Owner).await?;
    let domain = app::testing::verified_domain(&workspace, "acme.io").await?;
    let inbox = create!(Inbox {
        workspace_id: workspace.id,
        identity_id: domain.id,
        name: "Support",
        local_part: "support",
        forwarded: true,
    })
    .await?;
    for (number, priority, status) in [
        (1, Priority::Urgent, ConversationStatus::Open),
        (2, Priority::None, ConversationStatus::Open),
        (3, Priority::Urgent, ConversationStatus::Closed),
    ] {
        create!(Conversation {
            workspace_id: workspace.id,
            inbox_id: inbox.id,
            number: number,
            subject: "Help",
            status: status,
            priority: priority,
            customer_email: "jane@example.com",
            last_message_at: laravel::now().timestamp(),
        })
        .await?;
    }

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("inboxes", 1)
        .equals("inboxes.0.open", 2)
        .equals("inboxes.0.unassigned", 2)
        .equals("inboxes.0.urgent", 1)
        .equals("inboxes.0.receiving", false);

    Ok(())
}
