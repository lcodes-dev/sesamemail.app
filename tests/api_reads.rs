use app::models::{ApiKey, IdentityKind, IdentityStatus, Role, Scope, Workspace};
use app::testing::{identity, member, sending_region};
use laravel::model::update;
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

async fn workspace_with_a_send(app: &Application) -> laravel::Result<(Workspace, String)> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, sender) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;
    app.post("/v1/send")
        .token(&sender)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);
    let (_, reader) = ApiKey::issue(&workspace, "Reader", Scope::Read, &user).await?;

    Ok((workspace, reader))
}

#[laravel::test]
async fn read_keys_list_and_show_messages(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (workspace, reader) = workspace_with_a_send(&app).await?;
    let message = workspace.messages().first_or_fail().await?;

    app.get("/v1/messages?state=queued")
        .token(&reader)
        .await
        .assert_ok()
        .assert_json_count_at("data", 1)
        .assert_json_path("data.0.recipients_preview", "a@example.com");
    app.get("/v1/messages?state=accepted")
        .token(&reader)
        .await
        .assert_json_count_at("data", 0);
    app.get(format!("/v1/messages/{}", message.id))
        .token(&reader)
        .await
        .assert_ok()
        .assert_json_path("state", "queued");

    Ok(())
}

#[laravel::test]
async fn other_workspaces_messages_are_not_found(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (workspace, _) = workspace_with_a_send(&app).await?;
    let message = workspace.messages().first_or_fail().await?;
    let (user, other) = member(Role::Owner).await?;
    let (_, theirs) = ApiKey::issue(&other, "Theirs", Scope::Full, &user).await?;

    app.get(format!("/v1/messages/{}", message.id))
        .token(&theirs)
        .await
        .assert_not_found();
    app.get("/v1/messages")
        .token(&theirs)
        .await
        .assert_json_count_at("data", 0);

    Ok(())
}

#[laravel::test]
async fn send_only_keys_cannot_read(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (_, sender) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;

    app.get("/v1/messages")
        .token(&sender)
        .await
        .assert_status(403)
        .assert_json_path("error.code", "scope");

    Ok(())
}

#[laravel::test]
async fn domains_are_listed_with_their_records(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, reader) = workspace_with_a_send(&app).await?;

    app.get("/v1/domains")
        .token(&reader)
        .await
        .assert_ok()
        .assert_json_path("data.0.name", "acme.io")
        .assert_json_path("data.0.status", "verified");

    Ok(())
}
