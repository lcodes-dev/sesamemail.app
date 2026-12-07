use std::time::Duration;

use laravel::cache;
use laravel::container::Inject;
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::task;
use laravel::time::{SignedDuration, Timestamp};
use serde::Serialize;
use serde_json::Value;

use crate::actions::pacer;
use crate::models::{
    AwsConnection, CampaignRecipient, ConnectionRegion, ConnectionStatus, Contact, ContactStatus, EmailEvent,
    EventType, InboundReceipt, Message, Origin, PolicyParameter, RecipientStatus, SIMULATOR_DOMAIN, Stream,
    Suppression, SuppressionReason, WiringStatus, WorkspaceRegion, domain_of,
};
use crate::services::aws::{AccessDenied, EventQueue, QueueMessage, Target};
use crate::webhooks;

const WAIT: Duration = Duration::from_secs(10);
const BATCH: u8 = 10;
const REGIONS_AT_ONCE: usize = 8;
const RECEIPTS_KEPT: SignedDuration = SignedDuration::from_hours(14 * 24);

/// How events flow in from one region of a connected account.
#[derive(Serialize)]
pub struct RegionHealth {
    pub id: Uuid,
    pub account: Option<String>,
    pub account_id: Option<String>,
    pub readable: bool,
    pub region: String,
    pub wiring_status: WiringStatus,
    pub last_event_at: Option<Timestamp>,
    pub waiting: Option<u64>,
    pub dead_letters: Option<u64>,
}

/// Every connected region, with what waits in its queue and its dead-letter queue.
pub async fn health(queue: &dyn EventQueue) -> laravel::Result<Vec<RegionHealth>> {
    let mut regions = Vec::new();
    for connection in AwsConnection::query().with(AwsConnection::workspace).get().await? {
        for region in connection.sorted_regions().await? {
            let target = connection.target(&region.region);
            let depth = async |url: Option<String>| queue.depth(&target, &url?).await.ok();

            regions.push(RegionHealth {
                id: region.id,
                account: connection
                    .workspace
                    .try_loaded()
                    .and_then(Option::as_ref)
                    .map(|workspace| workspace.name.clone()),
                account_id: connection.account_id.clone(),
                readable: connection.status != ConnectionStatus::Degraded,
                waiting: depth(region.queue_url.clone()).await,
                dead_letters: depth(region.queue_url.as_ref().map(|url| format!("{url}-dlq"))).await,
                region: region.region,
                wiring_status: region.wiring_status,
                last_event_at: region.last_event_at,
            });
        }
    }

    Ok(regions)
}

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
    let Some(kind) = event["eventType"].as_str().and_then(EventType::from_ses) else {
        return drop_one("malformed").await;
    };
    let configuration_set = tag(&event, "ses:configuration-set").unwrap_or_default();
    let Some((workspace_region, stream)) = registered(region, &configuration_set).await? else {
        return drop_one("unregistered_config_set").await;
    };

    let (region_id, received_at) = (region.id, laravel::now().timestamp());

    db::transaction(async |_| {
        let inserted = db::query!(
            "INSERT INTO inbound_receipts (sns_message_id, connection_region_id, received_at)
             VALUES ({sns_id}, {region_id}, {received_at}) ON CONFLICT DO NOTHING"
        )
        .update()
        .await?;
        if inserted == 0 {
            return Ok(());
        }

        let ses_message_id = event["mail"]["messageId"].as_str().unwrap_or_default().to_owned();
        let message = attributed(&workspace_region, &event, &ses_message_id).await?;
        let recipient = campaign_recipient(&workspace_region, &event).await?;
        // A transactional config set event with no Sesame message was sent straight through SES.
        let stream = match (stream, &message) {
            (Stream::Transactional, None) => Stream::External,
            (stream, _) => stream,
        };
        let occurred_at = occurred_at(&event, kind);

        let workspace = workspace_region.workspace().first_or_fail().await?;
        let sanitised = sanitised(event.clone());
        for address in recipients(&event, kind) {
            let stored = create!(EmailEvent {
                workspace_id: workspace_region.workspace_id,
                region: region.region.clone(),
                message_id: message.as_ref().map(|message| message.id),
                campaign_id: recipient.as_ref().map(|recipient| recipient.campaign_id),
                campaign_recipient_id: recipient.as_ref().map(|recipient| recipient.id),
                stream: stream,
                event_type: kind,
                subtype: subtype(&event, kind),
                recipient: address.clone(),
                ses_message_id: ses_message_id.clone(),
                detail: detail(&event, kind),
                client_ref: message.as_ref().and_then(|message| message.client_ref.clone()),
                payload: sanitised.clone(),
                occurred_at: occurred_at,
                received_at: laravel::now(),
            })
            .await?;
            webhooks::notify(&workspace, kind.as_str(), Some(stored.id), stored.webhook_data()).await?;
            count(&workspace_region, kind).await?;
            suppress(&stored, &event).await?;
        }
        if let Some(recipient) = recipient {
            settle_recipient(recipient, &ses_message_id).await?;
        }

        if let Some(mut message) = message {
            update!(message {
                last_event: Some(kind.as_str().to_owned()),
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

async fn campaign_recipient(
    workspace_region: &WorkspaceRegion,
    event: &Value,
) -> laravel::Result<Option<CampaignRecipient>> {
    let Some(id) = tag(event, "sesame_recipient").and_then(|id| id.parse::<Uuid>().ok()) else {
        return Ok(None);
    };

    CampaignRecipient::query()
        .filter(CampaignRecipient::id.eq(id) & CampaignRecipient::workspace_id.eq(workspace_region.workspace_id))
        .first()
        .await
}

/// Any event proves SES took the email, which settles a send the pacer couldn't be sure about.
async fn settle_recipient(mut recipient: CampaignRecipient, ses_message_id: &str) -> laravel::Result<()> {
    if !matches!(recipient.status, RecipientStatus::Uncertain | RecipientStatus::Sending) {
        return Ok(());
    }
    let campaign_id = recipient.campaign_id;
    update!(recipient {
        status: RecipientStatus::Sent,
        ses_message_id: Some(ses_message_id.to_owned()),
        sent_at: Some(laravel::now().timestamp()),
    })
    .await?;

    pacer::finish_if_done(campaign_id).await
}

fn tag(event: &Value, name: &str) -> Option<String> {
    event["mail"]["tags"][name][0].as_str().map(str::to_owned)
}

/// The object SES puts an event type's details in, such as `bounce` for a Bounce.
fn section(kind: EventType) -> Option<&'static str> {
    Some(match kind {
        EventType::Bounce => "bounce",
        EventType::Complaint => "complaint",
        EventType::Delivery => "delivery",
        EventType::DeliveryDelay => "deliveryDelay",
        EventType::Open => "open",
        EventType::Click => "click",
        EventType::Reject => "reject",
        _ => return None,
    })
}

fn recipients(event: &Value, kind: EventType) -> Vec<String> {
    let list = match kind {
        EventType::Bounce => &event["bounce"]["bouncedRecipients"],
        EventType::Complaint => &event["complaint"]["complainedRecipients"],
        EventType::DeliveryDelay => &event["deliveryDelay"]["delayedRecipients"],
        EventType::Delivery => &event["delivery"]["recipients"],
        _ => &event["mail"]["destination"],
    };

    list.as_array()
        .into_iter()
        .flatten()
        .filter_map(|item| item["emailAddress"].as_str().or(item.as_str()))
        .map(str::to_lowercase)
        .collect()
}

fn occurred_at(event: &Value, kind: EventType) -> Timestamp {
    let details = section(kind).map_or(&event["mail"], |section| &event[section]);

    details["timestamp"]
        .as_str()
        .or(event["mail"]["timestamp"].as_str())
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

/// A one-line summary, such as `Permanent · General · 550 5.1.1 user unknown`.
fn detail(event: &Value, kind: EventType) -> Option<String> {
    let fields: &[&str] = match kind {
        EventType::Delivery => &["smtpResponse", "reportingMTA"],
        EventType::Bounce => &["bounceType", "bounceSubType"],
        EventType::Complaint => &["complaintSubType", "complaintFeedbackType"],
        EventType::DeliveryDelay => &["delayType"],
        EventType::Open => &["userAgent"],
        EventType::Click => &["link"],
        EventType::Reject => &["reason"],
        _ => &[],
    };
    let details = section(kind).map_or(&Value::Null, |section| &event[section]);
    let first_recipient = match kind {
        EventType::Bounce => &details["bouncedRecipients"][0]["diagnosticCode"],
        EventType::DeliveryDelay => &details["delayedRecipients"][0]["status"],
        _ => &Value::Null,
    };

    let parts: Vec<&str> = fields
        .iter()
        .map(|field| &details[*field])
        .chain([first_recipient])
        .filter_map(Value::as_str)
        .filter(|part| !part.is_empty())
        .collect();

    (!parts.is_empty()).then(|| parts.join(" · "))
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

/// A permanent bounce or a complaint stops all further mail to the address, and marks the contact.
async fn suppress(stored: &EmailEvent, event: &Value) -> laravel::Result<()> {
    let (workspace_id, recipient) = (stored.workspace_id, stored.recipient.as_str());
    let (reason, status, detail) = match stored.event_type {
        EventType::Bounce if event["bounce"]["bounceType"] == "Permanent" => (
            SuppressionReason::Bounce,
            ContactStatus::Bounced,
            bounce_reason(event["bounce"]["bounceSubType"].as_str()),
        ),
        EventType::Complaint => (
            SuppressionReason::Complaint,
            ContactStatus::Complained,
            "Marked as spam",
        ),
        _ => return Ok(()),
    };
    if domain_of(recipient) == SIMULATOR_DOMAIN {
        return Ok(());
    }

    let origin = Origin {
        detail: Some(detail.to_owned()),
        email_event_id: Some(stored.id),
        ..Origin::default()
    };
    Suppression::add(workspace_id, recipient, reason, "ses", origin).await?;
    Contact::query()
        .filter(Contact::workspace_id.eq(workspace_id) & Contact::email.eq(recipient))
        .update()
        .status(status)
        .await
        .map(drop)
}

fn bounce_reason(subtype: Option<&str>) -> &'static str {
    match subtype {
        Some("NoEmail") => "Mailbox doesn’t exist",
        Some("Suppressed" | "OnAccountSuppressionList") => "On the SES suppression list",
        Some("MailboxFull") => "Mailbox full",
        Some("MessageTooLarge") => "Message too large",
        Some("ContentRejected" | "AttachmentRejected") => "Content rejected",
        _ => "Address refused by the receiving server",
    }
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
    let workspace_id = workspace_region.workspace_id;
    let region = &workspace_region.region;
    let day = laravel::time::today();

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
