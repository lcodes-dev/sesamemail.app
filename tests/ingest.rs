use app::ingest;
use app::models::{
    ApiKey, AwsConnection, ConnectionRegion, ConnectionStatus, EmailEvent, EventType, IdentityKind, IdentityStatus,
    Message, Role, Stream, Workspace, WorkspaceRegion,
};
use app::services::aws::{ACCOUNT_ID, FakeAws, QueueMessage};
use app::testing::{identity, member, sending_region};
use laravel::db;
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

async fn workspace() -> laravel::Result<(Workspace, WorkspaceRegion, String)> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;

    Ok((workspace, region, key))
}

fn notification(topic: &str, event: Value) -> QueueMessage {
    QueueMessage {
        message_id: "sqs-1".into(),
        receipt_handle: "handle".into(),
        body: json!({
            "Type": "Notification",
            "MessageId": "sns-1",
            "TopicArn": topic,
            "Message": event.to_string(),
        })
        .to_string(),
    }
}

fn topic() -> String {
    format!("arn:aws:sns:eu-west-1:{ACCOUNT_ID}:sesame-events")
}

fn bounce(configuration_set: &str) -> Value {
    json!({
        "eventType": "Bounce",
        "mail": {
            "timestamp": "2026-12-03T10:00:00Z",
            "messageId": "ses-elsewhere",
            "destination": ["gone@example.com"],
            "headers": [{ "name": "Subject", "value": "Hi" }],
            "tags": { "ses:configuration-set": [configuration_set] },
        },
        "bounce": {
            "bounceType": "Permanent",
            "bounceSubType": "General",
            "bouncedRecipients": [{ "emailAddress": "Gone@Example.com", "diagnosticCode": "550 5.1.1 user unknown" }],
            "timestamp": "2026-12-03T10:00:05Z",
            "remoteMtaIp": "203.0.113.9",
        },
    })
}

async fn connection_region(region: &WorkspaceRegion) -> laravel::Result<ConnectionRegion> {
    region.connection_region().first_or_fail().await
}

async fn drops(reason: &str) -> laravel::Result<Option<i64>> {
    db::query!("SELECT count FROM ingest_drops WHERE reason = {reason}")
        .scalar::<i64>()
        .await
}

#[laravel::test]
async fn a_sends_events_are_stored_and_attributed(app: Application) -> laravel::Result<()> {
    let (workspace, _, key) = workspace().await?;
    app.post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);

    app.tick("ses.ingest").await?;

    let message = workspace.messages().first_or_fail().await?;
    let events = workspace
        .email_events()
        .order_by(EmailEvent::received_at.asc())
        .get()
        .await?;
    let types: Vec<EventType> = events.iter().map(|event| event.event_type).collect();
    assert_eq!(types, [EventType::Send, EventType::Delivery]);
    assert!(
        events
            .iter()
            .all(|event| event.message_id == Some(message.id) && event.stream == Stream::Transactional)
    );
    assert_eq!(
        Message::find_or_fail(message.id).await?.last_event.as_deref(),
        Some("delivery")
    );
    let delivered = db::query!("SELECT count FROM usage_daily WHERE metric = 'delivered'")
        .scalar::<i64>()
        .await?;
    assert_eq!(delivered, Some(1));

    Ok(())
}

#[laravel::test]
async fn events_without_a_known_message_are_external_and_sanitised(_app: Application) -> laravel::Result<()> {
    let (workspace, region, _) = workspace().await?;
    let configuration_set = region.config_set.clone().unwrap_or_default();

    ingest::ingest(
        &connection_region(&region).await?,
        &notification(&topic(), bounce(&configuration_set)),
    )
    .await?;

    let event = workspace.email_events().first_or_fail().await?;
    assert_eq!(event.stream, Stream::External);
    assert_eq!(event.recipient, "gone@example.com");
    assert_eq!(
        event.detail.as_deref(),
        Some("Permanent · General · 550 5.1.1 user unknown")
    );
    assert!(event.payload["mail"].get("headers").is_none());
    assert!(event.payload["mail"]["tags"].get("ses:configuration-set").is_none());

    Ok(())
}

#[laravel::test]
async fn a_repeated_sns_delivery_is_stored_once(_app: Application) -> laravel::Result<()> {
    let (workspace, region, _) = workspace().await?;
    let message = notification(&topic(), bounce(&region.config_set.clone().unwrap_or_default()));
    let connection_region = connection_region(&region).await?;

    ingest::ingest(&connection_region, &message).await?;
    ingest::ingest(&connection_region, &message).await?;

    assert_eq!(workspace.email_events().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn unknown_sources_and_configuration_sets_are_dropped(_app: Application) -> laravel::Result<()> {
    let (workspace, region, _) = workspace().await?;
    let connection_region = connection_region(&region).await?;
    let configuration_set = region.config_set.clone().unwrap_or_default();

    ingest::ingest(
        &connection_region,
        &notification("arn:aws:sns:eu-west-1:999:other", bounce(&configuration_set)),
    )
    .await?;
    ingest::ingest(&connection_region, &notification(&topic(), bounce("someone-else"))).await?;
    ingest::ingest(
        &connection_region,
        &QueueMessage {
            body: "not json".into(),
            ..notification(&topic(), json!({}))
        },
    )
    .await?;

    assert_eq!(workspace.email_events().count().await?, 0);
    assert_eq!(drops("unregistered_source").await?, Some(1));
    assert_eq!(drops("unregistered_config_set").await?, Some(1));
    assert_eq!(drops("malformed").await?, Some(1));

    Ok(())
}

#[laravel::test]
async fn a_queue_sesame_cannot_read_degrades_the_connection(app: Application) -> laravel::Result<()> {
    let (workspace, _, _) = workspace().await?;
    app.resolve::<FakeAws>().await.deny("sqs:ReceiveMessage");

    app.tick("ses.ingest").await?;

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.status, ConnectionStatus::Degraded);

    Ok(())
}

#[laravel::test]
async fn hard_bounces_suppress_the_address_but_simulator_ones_do_not(_app: Application) -> laravel::Result<()> {
    let (workspace, region, _) = workspace().await?;
    let connection_region = connection_region(&region).await?;
    let configuration_set = region.config_set.clone().unwrap_or_default();
    let mut simulated = bounce(&configuration_set);
    simulated["bounce"]["bouncedRecipients"][0]["emailAddress"] = json!("bounce@simulator.amazonses.com");
    let mut simulated = notification(&topic(), simulated);
    simulated.body = simulated.body.replace("sns-1", "sns-2");

    ingest::ingest(&connection_region, &notification(&topic(), bounce(&configuration_set))).await?;
    ingest::ingest(&connection_region, &simulated).await?;

    let suppressed = workspace.suppressions().get().await?;
    assert_eq!(suppressed.len(), 1);
    assert_eq!(suppressed[0].email, "gone@example.com");
    assert_eq!(
        suppressed[0].detail.as_deref(),
        Some("Address refused by the receiving server")
    );
    assert!(suppressed[0].email_event_id.is_some());

    Ok(())
}
