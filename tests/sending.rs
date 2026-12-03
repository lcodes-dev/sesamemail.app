use app::models::{
    ApiKey, ConnectionRegion, IdentityKind, IdentityStatus, Message, MessageState, RegionStatus, Role, Scope,
    SendingStatus, Suppression, SuppressionReason, TransientPayload, Workspace, WorkspaceRegion,
};
use app::testing::{identity, member, sending_region};
use laravel::db;
use laravel::model::{create, update};
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

struct Sending {
    workspace: Workspace,
    region: WorkspaceRegion,
    key: String,
}

async fn sending(scope: Scope) -> laravel::Result<Sending> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    verified(&region, IdentityKind::Domain, "acme.io").await?;
    let (_, key) = ApiKey::issue(&workspace, "App", scope, &user).await?;

    Ok(Sending { workspace, region, key })
}

async fn verified(region: &WorkspaceRegion, kind: IdentityKind, name: &str) -> laravel::Result<()> {
    let mut identity = identity(region, kind, name).await?;
    update!(identity {
        status: IdentityStatus::Verified
    })
    .await
    .map(drop)
}

fn email(to: &str) -> Value {
    json!({ "from": "Acme <hello@acme.io>", "to": [to], "subject": "Hi", "text": "Hello" })
}

#[laravel::test]
async fn a_send_is_queued_with_its_content(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let sending = sending(Scope::Send).await?;

    let response = app
        .post("/v1/send")
        .token(&sending.key)
        .json(email("Giulia@Example.com"))
        .await;
    response
        .assert_status(202)
        .assert_json_path("state", "queued")
        .assert_header_present("location");

    let message = sending.workspace.messages().first_or_fail().await?;
    assert_eq!(message.state, MessageState::Queued);
    assert_eq!(message.from_address, "hello@acme.io");
    assert_eq!(message.recipients_preview, "giulia@example.com");
    let payload = TransientPayload::find_or_fail(message.id).await?;
    assert_eq!(payload.content.to, ["giulia@example.com"]);
    let accepted = db::query!("SELECT count FROM usage_daily WHERE metric = 'accepted'")
        .scalar::<i64>()
        .await?;
    assert_eq!(accepted, Some(1));

    Ok(())
}

#[laravel::test]
async fn requests_without_a_valid_key_are_unauthenticated(app: Application) -> laravel::Result<()> {
    sending(Scope::Send).await?;

    app.post("/v1/send")
        .json(email("a@example.com"))
        .await
        .assert_unauthorized();
    app.post("/v1/send")
        .token("ssm_live_nope_nope")
        .json(email("a@example.com"))
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn read_only_keys_cannot_send(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Read).await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("a@example.com"))
        .await
        .assert_status(403)
        .assert_json_path("error.code", "scope");

    Ok(())
}

#[laravel::test]
async fn invalid_requests_are_refused_in_the_api_error_shape(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("not an address"))
        .await
        .assert_status(422)
        .assert_json_path("error.code", "validation")
        .assert_json_path_where("error.details", |details: Value| details.get("to.0").is_some());

    app.post("/v1/send")
        .token(&sending.key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi" }))
        .await
        .assert_status(422)
        .assert_json_path("error.code", "validation");

    assert!(!sending.workspace.messages().exists().await?);

    Ok(())
}

#[laravel::test]
async fn senders_must_be_verified_domains_or_exact_addresses(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;
    verified(&sending.region, IdentityKind::Email, "me@solo.dev").await?;
    let from = |from: &str| json!({ "from": from, "to": ["a@example.com"], "subject": "Hi", "text": "Hello" });

    for allowed in ["anyone@acme.io", "me@solo.dev"] {
        app.post("/v1/send")
            .token(&sending.key)
            .json(from(allowed))
            .await
            .assert_status(202);
    }
    for refused in ["someone@solo.dev", "hello@other.io"] {
        app.post("/v1/send")
            .token(&sending.key)
            .json(from(refused))
            .await
            .assert_status(422)
            .assert_json_path("error.code", "sender");
    }

    Ok(())
}

#[laravel::test]
async fn sandbox_regions_only_send_to_verified_or_simulator_addresses(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;
    let mut connection_region = sending.region.connection_region().first_or_fail().await?;
    update!(connection_region {
        status: RegionStatus::Sandbox
    })
    .await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("success@simulator.amazonses.com"))
        .await
        .assert_status(202);
    app.post("/v1/send")
        .token(&sending.key)
        .json(email("team@acme.io"))
        .await
        .assert_status(202);
    app.post("/v1/send")
        .token(&sending.key)
        .json(email("a@example.com"))
        .await
        .assert_status(422)
        .assert_json_path("error.code", "sandbox")
        .assert_json_path("error.details.recipients.0", "a@example.com");

    Ok(())
}

#[laravel::test]
async fn regions_aws_has_stopped_cannot_send(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;
    let mut connection_region: ConnectionRegion = sending.region.connection_region().first_or_fail().await?;
    update!(connection_region { sending_enabled: false }).await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("a@example.com"))
        .await
        .assert_status(409)
        .assert_json_path("error.code", "region");

    Ok(())
}

#[laravel::test]
async fn suppressed_recipients_are_refused(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;
    create!(Suppression {
        workspace_id: sending.workspace.id,
        email: "gone@example.com",
        reason: SuppressionReason::Bounce,
        created_at: laravel::now(),
    })
    .await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("gone@example.com"))
        .await
        .assert_status(422)
        .assert_json_path("error.code", "suppression")
        .assert_json_path("error.details.suppressed.0", "gone@example.com");

    Ok(())
}

#[laravel::test]
async fn the_workspace_daily_quota_counts_recipients(app: Application) -> laravel::Result<()> {
    let mut sending = sending(Scope::Send).await?;
    update!(sending.region { daily_quota: Some(2) }).await?;
    let two =
        json!({ "from": "hello@acme.io", "to": ["a@example.com", "b@example.com"], "subject": "Hi", "text": "Hello" });

    app.post("/v1/send")
        .token(&sending.key)
        .json(two.clone())
        .await
        .assert_status(202);
    app.post("/v1/send")
        .token(&sending.key)
        .json(email("c@example.com"))
        .await
        .assert_status(429)
        .assert_json_path("error.code", "quota");

    Ok(())
}

#[laravel::test]
async fn suspended_workspaces_cannot_send(app: Application) -> laravel::Result<()> {
    let mut sending = sending(Scope::Send).await?;
    update!(sending.workspace { sending_status: SendingStatus::Suspended }).await?;

    app.post("/v1/send")
        .token(&sending.key)
        .json(email("a@example.com"))
        .await
        .assert_status(403)
        .assert_json_path("error.code", "workspace_suspended");

    Ok(())
}

#[laravel::test]
async fn an_idempotency_key_replays_the_same_request_once(app: Application) -> laravel::Result<()> {
    let sending = sending(Scope::Send).await?;
    let send = |body: Value| {
        app.post("/v1/send")
            .token(&sending.key)
            .header("idempotency-key", "order-42")
            .json(body)
    };

    let first = send(email("a@example.com")).await;
    first.assert_status(202);
    let id = first.json()["id"].clone();

    send(email("a@example.com"))
        .await
        .assert_status(200)
        .assert_json_path("id", id);
    send(email("b@example.com"))
        .await
        .assert_status(409)
        .assert_json_path("error.code", "idempotency_conflict");

    assert_eq!(Message::query().count().await?, 1);

    Ok(())
}
