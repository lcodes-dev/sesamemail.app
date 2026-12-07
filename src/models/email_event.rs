use laravel::db;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use crate::models::{Message, Workspace, WorkspaceMode};

#[model]
pub struct EmailEvent {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub region: String,
    pub message_id: Option<Uuid>,
    pub campaign_id: Option<Uuid>,
    pub campaign_recipient_id: Option<Uuid>,
    pub stream: Stream,
    pub event_type: EventType,
    pub subtype: Option<String>,
    pub recipient: String,
    pub ses_message_id: String,
    pub detail: Option<String>,
    pub client_ref: Option<String>,
    pub payload: Value,
    pub occurred_at: Timestamp,
    pub received_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub message: BelongsTo<Option<Message>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Stream {
    Transactional,
    Marketing,
    External,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum EventType {
    Send,
    Reject,
    Bounce,
    Complaint,
    Delivery,
    DeliveryDelay,
    Open,
    Click,
    RenderingFailure,
    Subscription,
}

impl EmailEvent {
    /// The last 48 hours of sends, deliveries, bounces and complaints for one workspace, or for every tenant.
    pub async fn stats(workspace_id: Option<Uuid>) -> laravel::Result<Stats> {
        let tenant = WorkspaceMode::Tenant;
        let now = laravel::now().timestamp();
        let since = now - SignedDuration::from_hours(48);

        let counts = db::query!(
            "SELECT event_type, FLOOR(EXTRACT(EPOCH FROM ({now} - occurred_at)) / 3600)::int AS hours_ago,
                    COUNT(*) AS count
             FROM email_events
             WHERE occurred_at > {since}
               AND workspace_id IN (SELECT id FROM workspaces
                                    WHERE id = {workspace_id} OR ({workspace_id}::uuid IS NULL AND mode = {tenant}))
               AND event_type IN ('send', 'delivery', 'bounce', 'complaint')
             GROUP BY 1, 2"
        )
        .select_as::<HourCount>()
        .await?;

        let mut stats = Stats::default();
        for HourCount {
            event_type,
            hours_ago,
            count,
        } in counts
        {
            let metric = match event_type {
                EventType::Send => &mut stats.sent,
                EventType::Delivery => &mut stats.delivered,
                EventType::Bounce => &mut stats.bounced,
                _ => &mut stats.complained,
            };
            match usize::try_from(hours_ago) {
                Ok(hour @ 0..24) => {
                    metric.total += count;
                    metric.hourly[23 - hour] += count;
                }
                _ => metric.before += count,
            }
        }

        Ok(stats)
    }

    pub fn webhook_data(&self) -> Value {
        json!({
            "message_id": self.message_id,
            "ses_message_id": self.ses_message_id,
            "recipient": self.recipient,
            "detail": self.detail,
            "campaign_id": self.campaign_id,
            "client_ref": self.client_ref,
            "event": self.payload,
        })
    }
}

impl EventType {
    /// The type SES names in an event's `eventType`.
    pub fn from_ses(name: &str) -> Option<Self> {
        Some(match name {
            "Send" => Self::Send,
            "Reject" => Self::Reject,
            "Bounce" => Self::Bounce,
            "Complaint" => Self::Complaint,
            "Delivery" => Self::Delivery,
            "DeliveryDelay" => Self::DeliveryDelay,
            "Open" => Self::Open,
            "Click" => Self::Click,
            "Rendering Failure" => Self::RenderingFailure,
            "Subscription" => Self::Subscription,
            _ => return None,
        })
    }

    pub fn as_str(self) -> &'static str {
        match self {
            Self::Send => "send",
            Self::Reject => "reject",
            Self::Bounce => "bounce",
            Self::Complaint => "complaint",
            Self::Delivery => "delivery",
            Self::DeliveryDelay => "delivery_delay",
            Self::Open => "open",
            Self::Click => "click",
            Self::RenderingFailure => "rendering_failure",
            Self::Subscription => "subscription",
        }
    }
}

#[model]
pub struct InboundReceipt {
    #[key]
    pub sns_message_id: String,
    pub connection_region_id: Uuid,
    pub received_at: Timestamp,
}

/// One metric over the last 24 hours: its total, the total the day before, and an hourly series, oldest first.
#[derive(Serialize)]
pub struct Metric {
    pub total: i64,
    pub before: i64,
    pub hourly: Vec<i64>,
}

impl Default for Metric {
    fn default() -> Self {
        Self {
            total: 0,
            before: 0,
            hourly: vec![0; 24],
        }
    }
}

#[derive(Default, Serialize)]
pub struct Stats {
    pub sent: Metric,
    pub delivered: Metric,
    pub bounced: Metric,
    pub complained: Metric,
}

#[derive(db::FromRow)]
struct HourCount {
    event_type: EventType,
    hours_ago: i32,
    count: i64,
}
