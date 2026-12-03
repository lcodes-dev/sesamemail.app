use app::http::handlers::events;
use app::models::{ApiKey, IdentityKind, IdentityStatus, Role, Scope};
use app::testing::{identity, member, sending_region};
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn members_browse_events_by_type_and_recipient(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Full, &user).await?;
    for to in ["a@example.com", "b@example.com"] {
        app.post("/v1/send")
            .token(&key)
            .json(json!({ "from": "hello@acme.io", "to": [to], "subject": "Hi", "text": "Hello" }))
            .await
            .assert_status(202);
    }
    app.tick("ses.ingest").await?;

    app.get(format!("{}?event_type=delivery", route!(events::index, &workspace)?))
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("events/Index")
        .has_count("events.data", 2)
        .has_count("counts", 2);
    app.get(format!(
        "{}?recipient=A@example.com",
        route!(events::index, &workspace)?
    ))
    .acting_as(&user)
    .await
    .assert_inertia()
    .has_count("events.data", 2);

    app.get("/v1/events?type=delivery&recipient=a@example.com")
        .token(&key)
        .await
        .assert_ok()
        .assert_json_count_at("data", 1)
        .assert_json_path("data.0.recipient", "a@example.com");

    Ok(())
}

#[laravel::test]
async fn full_keys_manage_suppressions(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (_, full) = ApiKey::issue(&workspace, "Full", Scope::Full, &user).await?;
    let (_, reader) = ApiKey::issue(&workspace, "Reader", Scope::Read, &user).await?;

    app.post("/v1/suppressions")
        .token(&reader)
        .json(json!({ "email": "a@example.com" }))
        .await
        .assert_status(403);
    app.post("/v1/suppressions")
        .token(&full)
        .json(json!({ "email": "A@example.com" }))
        .await
        .assert_ok();
    app.get("/v1/suppressions")
        .token(&reader)
        .await
        .assert_json_path("data.0.email", "a@example.com");
    app.delete("/v1/suppressions/a@example.com")
        .token(&full)
        .await
        .assert_status(204);

    assert!(!workspace.suppressions().exists().await?);

    Ok(())
}
