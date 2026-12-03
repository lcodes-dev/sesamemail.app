use app::models::{
    ApiKey, DeliveryStatus, EmailEvent, IdentityKind, IdentityStatus, Message, Role, Scope, Webhook, WebhookDelivery,
};
use app::testing::{identity, member, sending_region};
use laravel::db;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use laravel::time::SignedDuration;
use serde_json::json;

#[laravel::test]
async fn an_api_send_ends_as_a_delivered_webhook(app: Application) -> laravel::Result<()> {
    let http = client::fake().with("hooks.acme.io/*", 200);
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    create!(Webhook {
        workspace_id: workspace.id,
        url: "https://hooks.acme.io/sesame",
        event_types: db::Json(vec!["delivery".to_owned()]),
        enabled: true,
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;

    let id = app
        .post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202)
        .json()["id"]
        .clone();
    app.tick("ses.ingest").await?;

    let message = workspace.messages().first_or_fail().await?;
    assert_eq!(serde_json::to_value(message.id)?, id);
    assert_eq!(
        Message::find_or_fail(message.id).await?.last_event.as_deref(),
        Some("delivery")
    );
    let delivery = WebhookDelivery::query().first_or_fail().await?;
    assert_eq!(delivery.status, DeliveryStatus::Delivered);
    http.assert_sent_count(1);

    Ok(())
}

#[laravel::test]
async fn old_events_receipts_and_deliveries_are_pruned(app: Application) -> laravel::Result<()> {
    let _http = client::fake();
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;
    app.post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);
    app.tick("ses.ingest").await?;

    app.travel(SignedDuration::from_hours(31 * 24));
    app::ingest::prune().await?;
    app::webhooks::prune().await?;

    assert_eq!(EmailEvent::query().count().await?, 0);
    assert_eq!(
        db::query!("SELECT COUNT(*) FROM inbound_receipts")
            .scalar::<i64>()
            .await?,
        Some(0)
    );

    Ok(())
}
