use std::time::Duration;

use laravel::cache;
use laravel::container::Inject;
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::task;
use laravel::time::{SignedDuration, Timestamp};
use serde_json::{Value, json};

use crate::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, EmailEvent, EventType, InboundReceipt, Message, PolicyParameter,
    SIMULATOR_DOMAIN, Stream, Suppression, SuppressionReason, WiringStatus, WorkspaceRegion, domain_of,
};
use crate::services::aws::{AccessDenied, EventQueue, QueueMessage, Target};
use crate::webhooks;

const WAIT: Duration = Duration::from_secs(10);
const BATCH: u8 = 10;
const REGIONS_AT_ONCE: usize = 8;
const RECEIPTS_KEPT: SignedDuration = SignedDuration::from_hours(14 * 24);

/// The `ses.ingest` tick: reads SES events from every wired region's queue.
pub async fn poll(queue: Inject<dyn EventQueue>) -> laravel::Result<()> {
    let regions = ConnectionRegion::query()
        .filter(ConnectionRegion::wiring_status.eq(WiringStatus::Ready) & ConnectionRegion::queue_url.is_not_null())
        .get()
        .await?;

    task::map(regions, REGIONS_AT_ONCE, async |region| {
        let lock = cache::lock(&format!("ingest:{}", region.id), 1.minutes())?;
        lock.get(async || poll_region(&*queue, &region).await).await.map(drop)
    })
    .await
    .map(drop)
}

async fn poll_region(queue: &dyn EventQueue, region: &ConnectionRegion) -> laravel::Result<()> {
    let target = Target {
        connection: region.aws_connection_id,
        region: region.region.clone(),
    };
    let queue_url = region.queue_url.clone().unwrap_or_default();

    let messages = match queue.receive(&target, &queue_url, BATCH, WAIT).await {
        Ok(messages) => messages,
        Err(error) if error.is::<AccessDenied>() => return degrade(region, &error).await,
        Err(error) => return Err(error),
    };

    let mut handled = Vec::new();
    for message in messages {
        ingest(region, &message).await?;
        handled.push(message.receipt_handle);
    }
    if !handled.is_empty() {
        queue.delete(&target, &queue_url, &handled).await?;
    }

    Ok(())
}

async fn degrade(region: &ConnectionRegion, error: &laravel::Error) -> laravel::Result<()> {
    let mut connection = AwsConnection::find_or_fail(region.aws_connection_id).await?;
    update!(connection {
        status: ConnectionStatus::Degraded,
        last_error: Some(format!("Sesame can't read SES events in {}: {error}", region.region)),
    })
    .await
    .map(drop)
}

/// One SQS message, in one transaction: a duplicate SNS delivery is a no-op.
pub async fn ingest(region: &ConnectionRegion, message: &QueueMessage) -> laravel::Result<()> {
    let Some((sns_id, topic, event)) = parse(&message.body) else {
        return drop_one("malformed").await;
    };
    if region.topic_arn.as_deref() != Some(topic.as_str()) {
        return drop_one("unregistered_source").await;
    }
    let Some(kind) = event_type(&event) else {
        return drop_one("malformed").await;
    };
    let configuration_set = tag(&event, "ses:configuration-set").unwrap_or_default();
    let Some((workspace_region, stream)) = registered(region, &configuration_set).await? else {
        return drop_one("unregistered_config_set").await;
    };

    let (region_id, now) = (region.id, laravel::now().timestamp());

    db::transaction(async |_| {
        let first = db::query!(
            "INSERT INTO inbound_receipts (sns_message_id, connection_region_id, received_at)
             VALUES ({sns_id}, {region_id}, {now}) ON CONFLICT DO NOTHING"
        )
        .update()
        .await?;
        if first == 0 {
            return Ok(());
        }

        let ses_message_id = event["mail"]["messageId"].as_str().unwrap_or_default().to_owned();
        let message = attributed(&workspace_region, &event, &ses_message_id).await?;
        let stream = match (stream, &message) {
            (Stream::Transactional, None) => Stream::External,
            (stream, _) => stream,
        };
        let occurred_at = occurred_at(&event, kind);

        let workspace = workspace_region.workspace().first_or_fail().await?;
        let sanitised = sanitised(event.clone());
        for recipient in recipients(&event, kind) {
            let stored = create!(EmailEvent {
                workspace_id: workspace_region.workspace_id,
                region: region.region.clone(),
                message_id: message.as_ref().map(|message| message.id),
                stream: stream,
                event_type: kind,
                subtype: subtype(&event, kind),
                recipient: recipient.clone(),
                ses_message_id: ses_message_id.clone(),
                detail: detail(&event, kind),
                client_ref: message.as_ref().and_then(|message| message.client_ref.clone()),
                payload: sanitised.clone(),
                occurred_at: occurred_at,
                received_at: laravel::now(),
            })
            .await?;
            let data = json!({
                "message_id": stored.message_id,
                "ses_message_id": stored.ses_message_id,
                "recipient": stored.recipient,
                "detail": stored.detail,
                "client_ref": stored.client_ref,
                "event": sanitised,
            });
            webhooks::notify(&workspace, &kind_name(kind), Some(stored.id), data).await?;
            count(&workspace_region, kind).await?;
            suppress(&workspace_region, &event, kind, &recipient).await?;
        }

        if let Some(mut message) = message {
            update!(message {
                last_event: Some(kind_name(kind)),
                last_event_at: Some(occurred_at)
            })
            .await?;
        }
        let mut region = region.clone();
        update!(region {
            last_event_at: Some(laravel::now())
        })
        .await
        .map(drop)
    })
    .await
}

fn parse(body: &str) -> Option<(String, String, Value)> {
    let envelope: Value = serde_json::from_str(body).ok()?;
    let event: Value = serde_json::from_str(envelope["Message"].as_str()?).ok()?;

    Some((
        envelope["MessageId"].as_str()?.to_owned(),
        envelope["TopicArn"].as_str()?.to_owned(),
        event,
    ))
}

/// Which workspace an event belongs to comes from our own records, never from the payload.
async fn registered(
    region: &ConnectionRegion,
    configuration_set: &str,
) -> laravel::Result<Option<(WorkspaceRegion, Stream)>> {
    let found = region
        .workspace_regions()
        .filter(
            WorkspaceRegion::config_set.eq(configuration_set) | WorkspaceRegion::mktg_config_set.eq(configuration_set),
        )
        .first()
        .await?;

    Ok(found.map(|workspace_region| {
        let stream = if workspace_region.config_set.as_deref() == Some(configuration_set) {
            Stream::Transactional
        } else {
            Stream::Marketing
        };
        (workspace_region, stream)
    }))
}

async fn attributed(
    workspace_region: &WorkspaceRegion,
    event: &Value,
    ses_message_id: &str,
) -> laravel::Result<Option<Message>> {
    let by_tag = tag(event, "sesame_message_id").and_then(|id| id.parse::<Uuid>().ok());
    let query = Message::query().filter(Message::workspace_id.eq(workspace_region.workspace_id));

    match by_tag {
        Some(id) => query.filter(Message::id.eq(id)).first().await,
        None => query.filter(Message::ses_message_id.eq(ses_message_id)).first().await,
    }
}

fn tag(event: &Value, name: &str) -> Option<String> {
    event["mail"]["tags"][name][0].as_str().map(str::to_owned)
}

fn event_type(event: &Value) -> Option<EventType> {
    Some(match event["eventType"].as_str()? {
        "Send" => EventType::Send,
        "Reject" => EventType::Reject,
        "Bounce" => EventType::Bounce,
        "Complaint" => EventType::Complaint,
        "Delivery" => EventType::Delivery,
        "DeliveryDelay" => EventType::DeliveryDelay,
        "Open" => EventType::Open,
        "Click" => EventType::Click,
        "Rendering Failure" => EventType::RenderingFailure,
        "Subscription" => EventType::Subscription,
        _ => return None,
    })
}

fn kind_name(kind: EventType) -> String {
    serde_json::to_value(kind)
        .ok()
        .and_then(|value| value.as_str().map(str::to_owned))
        .unwrap_or_default()
}

fn recipients(event: &Value, kind: EventType) -> Vec<String> {
    let addresses = |list: &Value, field: Option<&str>| -> Vec<String> {
        list.as_array()
            .into_iter()
            .flatten()
            .filter_map(|item| match field {
                Some(field) => item[field].as_str(),
                None => item.as_str(),
            })
            .map(str::to_lowercase)
            .collect()
    };

    match kind {
        EventType::Bounce => addresses(&event["bounce"]["bouncedRecipients"], Some("emailAddress")),
        EventType::Complaint => addresses(&event["complaint"]["complainedRecipients"], Some("emailAddress")),
        EventType::Delivery => addresses(&event["delivery"]["recipients"], None),
        EventType::DeliveryDelay => addresses(&event["deliveryDelay"]["delayedRecipients"], Some("emailAddress")),
        _ => addresses(&event["mail"]["destination"], None),
    }
}

fn occurred_at(event: &Value, kind: EventType) -> Timestamp {
    let field = match kind {
        EventType::Bounce => &event["bounce"]["timestamp"],
        EventType::Complaint => &event["complaint"]["timestamp"],
        EventType::Delivery => &event["delivery"]["timestamp"],
        EventType::DeliveryDelay => &event["deliveryDelay"]["timestamp"],
        EventType::Open => &event["open"]["timestamp"],
        EventType::Click => &event["click"]["timestamp"],
        _ => &event["mail"]["timestamp"],
    };

    field
        .as_str()
        .and_then(|timestamp| timestamp.parse().ok())
        .unwrap_or_else(|| laravel::now().timestamp())
}

fn subtype(event: &Value, kind: EventType) -> Option<String> {
    let value = match kind {
        EventType::Bounce => &event["bounce"]["bounceType"],
        EventType::Complaint => &event["complaint"]["complaintFeedbackType"],
        EventType::DeliveryDelay => &event["deliveryDelay"]["delayType"],
        _ => return None,
    };

    value.as_str().map(str::to_owned)
}

fn detail(event: &Value, kind: EventType) -> Option<String> {
    let text = |value: &Value| value.as_str().unwrap_or_default().to_owned();
    let parts = match kind {
        EventType::Delivery => vec![
            text(&event["delivery"]["smtpResponse"]),
            text(&event["delivery"]["reportingMTA"]),
            event["delivery"]["processingTimeMillis"]
                .as_u64()
                .map(|ms| format!("{ms} ms"))
                .unwrap_or_default(),
        ],
        EventType::Bounce => vec![
            text(&event["bounce"]["bounceType"]),
            text(&event["bounce"]["bounceSubType"]),
            text(&event["bounce"]["bouncedRecipients"][0]["diagnosticCode"]),
        ],
        EventType::Complaint => vec![
            text(&event["complaint"]["complaintSubType"]),
            text(&event["complaint"]["complaintFeedbackType"]),
        ],
        EventType::DeliveryDelay => vec![
            text(&event["deliveryDelay"]["delayType"]),
            text(&event["deliveryDelay"]["delayedRecipients"][0]["status"]),
        ],
        EventType::Open => vec![text(&event["open"]["userAgent"])],
        EventType::Click => vec![text(&event["click"]["link"])],
        EventType::Reject => vec![text(&event["reject"]["reason"])],
        _ => Vec::new(),
    };
    let detail = parts
        .into_iter()
        .filter(|part| !part.is_empty())
        .collect::<Vec<_>>()
        .join(" · ");

    (!detail.is_empty()).then_some(detail)
}

/// Keeps what helps explain a delivery and drops what identifies people beyond the recipient: headers and IPs.
fn sanitised(mut event: Value) -> Value {
    if let Some(mail) = event["mail"].as_object_mut() {
        mail.remove("headers");
        mail.remove("commonHeaders");
        mail.remove("headersTruncated");
        if let Some(tags) = mail.get_mut("tags").and_then(Value::as_object_mut) {
            tags.retain(|name, _| !name.starts_with("ses:") && !name.starts_with("sesame_"));
        }
    }
    strip_ip_addresses(&mut event);

    event
}

fn strip_ip_addresses(value: &mut Value) {
    match value {
        Value::Object(map) => {
            map.remove("ipAddress");
            map.values_mut().for_each(strip_ip_addresses);
        }
        Value::Array(items) => items.iter_mut().for_each(strip_ip_addresses),
        _ => {}
    }
}

async fn suppress(
    workspace_region: &WorkspaceRegion,
    event: &Value,
    kind: EventType,
    recipient: &str,
) -> laravel::Result<()> {
    let reason = match kind {
        EventType::Bounce if event["bounce"]["bounceType"] == "Permanent" => SuppressionReason::Bounce,
        EventType::Complaint => SuppressionReason::Complaint,
        _ => return Ok(()),
    };
    if domain_of(recipient) == SIMULATOR_DOMAIN {
        return Ok(());
    }

    Suppression::add(workspace_region.workspace_id, recipient, reason, "ses", None).await
}

async fn count(workspace_region: &WorkspaceRegion, kind: EventType) -> laravel::Result<()> {
    let metric = match kind {
        EventType::Send => "sent",
        EventType::Delivery => "delivered",
        EventType::Bounce => "bounced",
        EventType::Complaint => "complained",
        EventType::Open => "opened",
        EventType::Click => "clicked",
        EventType::Reject => "rejected",
        _ => return Ok(()),
    };
    let (workspace_id, region, day) = (
        workspace_region.workspace_id,
        &workspace_region.region,
        laravel::time::today(),
    );

    db::query!(
        "INSERT INTO usage_daily (workspace_id, region, day, metric, count) VALUES ({workspace_id}, {region}, {day}, {metric}, 1)
         ON CONFLICT (workspace_id, region, day, metric) DO UPDATE SET count = usage_daily.count + 1"
    )
    .statement()
    .await
    .map(drop)
}

async fn drop_one(reason: &str) -> laravel::Result<()> {
    let day = laravel::time::today();

    db::query!(
        "INSERT INTO ingest_drops (day, reason, count) VALUES ({day}, {reason}, 1)
         ON CONFLICT (day, reason) DO UPDATE SET count = ingest_drops.count + 1"
    )
    .statement()
    .await
    .map(drop)
}

/// Events are kept for `events.retention_days`; SNS ids only as long as SNS might redeliver.
pub async fn prune() -> laravel::Result<()> {
    let days: i64 = PolicyParameter::current("events.retention_days").await?;
    let now = laravel::now().timestamp();

    EmailEvent::query()
        .filter(EmailEvent::occurred_at.lt(now - SignedDuration::from_hours(days * 24)))
        .delete()
        .await?;
    InboundReceipt::query()
        .filter(InboundReceipt::received_at.lt(now - RECEIPTS_KEPT))
        .delete()
        .await
        .map(drop)
}
