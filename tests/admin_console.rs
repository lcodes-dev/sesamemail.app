use app::http::handlers::admin::{dead_letter_replays, overview, settings, tenants};
use app::models::{ApiKey, IdentityKind, IdentityStatus, PlatformRole, Role, SendingStatus, User, WorkspaceMode};
use app::services::aws::FakeAws;
use app::testing::{identity, member, sending_region, tenant_region};
use app::workflows::VerifyIdentity;
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::json;

/// A tenant that sent to two recipients, one of whom bounced.
async fn busy_tenant(app: &Application) -> laravel::Result<()> {
    let (user, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        mode: WorkspaceMode::Tenant,
        sending_status: SendingStatus::Active,
    })
    .await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;
    for to in ["a@example.com", "bounce@example.com"] {
        app.post("/v1/send")
            .token(&key)
            .json(json!({ "from": "hello@acme.io", "to": [to], "subject": "Hi", "text": "Hello" }))
            .await
            .assert_status(202);
    }

    app.tick("ses.ingest").await
}

#[laravel::test]
async fn the_overview_adds_up_every_tenants_sending(app: Application) -> laravel::Result<()> {
    busy_tenant(&app).await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.get(route!(overview::show)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("admin/Overview")
        .equals("stats.sent.total", 2)
        .equals("stats.bounced.total", 1)
        .has_count("tenants", 1)
        .equals("tenants.0.sent", 2)
        .equals("tenants.0.bounced", 1)
        .has_count("ingest", 1)
        .equals("ingest.0.waiting", 0);
    let (member, _) = member(Role::Owner).await?;
    app.get(route!(overview::show)?)
        .acting_as(&member)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn tenants_show_what_they_sent_against_their_quota(app: Application) -> laravel::Result<()> {
    busy_tenant(&app).await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.get(route!(tenants::index)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .equals("serving", true)
        .equals("tenants.0.sent", 2)
        .has("tenants.0.daily_quota");

    Ok(())
}

#[laravel::test]
async fn settings_show_ingest_for_every_region(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    sending_region(&workspace, "eu-west-1").await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;

    app.get(route!(settings::show)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("admin/Settings")
        .has_count("regions", 1)
        .equals("regions.0.waiting", 0)
        .equals("regions.0.dead_letters", 0);
    app.get("/admin/ingest").acting_as(&admin).await.assert_redirect();

    Ok(())
}

#[laravel::test]
async fn owners_replay_dead_letters(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;
    let support = User::factory().platform(PlatformRole::Support).create().await?;
    let replay = json!({ "connection_region_id": region.connection_region_id });

    app.post(route!(dead_letter_replays::store)?)
        .acting_as(&support)
        .json(replay.clone())
        .await
        .assert_forbidden();
    app.post(route!(dead_letter_replays::store)?)
        .acting_as(&admin)
        .json(replay)
        .await
        .assert_redirect_to(route!(settings::show)?);
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("sqs:StartMessageMoveTask"), 1);

    Ok(())
}
