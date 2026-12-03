use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::{Message, Workspace};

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

#[model]
pub struct InboundReceipt {
    #[key]
    pub sns_message_id: String,
    pub connection_region_id: Uuid,
    pub received_at: Timestamp,
}
