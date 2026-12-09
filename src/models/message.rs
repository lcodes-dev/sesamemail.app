use laravel::crypt::Encrypted;
use laravel::db;
use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{ApiKey, ConnectionRegion, Identity, Workspace};

#[model]
pub struct Message {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub connection_region_id: Uuid,
    pub identity_id: Option<Uuid>,
    pub region: String,
    pub source: Source,
    pub api_key_id: Option<Uuid>,
    #[serde(skip)]
    pub idempotency_key_digest: Option<String>,
    #[serde(skip)]
    pub request_digest: String,
    pub from_address: String,
    pub to_count: i32,
    pub cc_count: i32,
    pub bcc_count: i32,
    pub recipients_preview: String,
    pub client_ref: Option<String>,
    pub state: MessageState,
    pub state_reason: Option<String>,
    pub ses_message_id: Option<String>,
    #[default]
    pub throttle_count: i32,
    pub last_event: Option<String>,
    pub last_event_at: Option<Timestamp>,
    pub claimed_at: Option<Timestamp>,
    pub terminal_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub connection_region: BelongsTo<ConnectionRegion>,
    #[belongs_to]
    pub identity: BelongsTo<Option<Identity>>,
    #[belongs_to]
    pub api_key: BelongsTo<Option<ApiKey>>,
    #[has_many]
    pub send_attempts: HasMany<SendAttempt>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Source {
    Api,
    Test,
    System,
    Inbox,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MessageState {
    Queued,
    Sending,
    Accepted,
    Rejected,
    Uncertain,
}

impl Message {
    pub fn recipient_count(&self) -> u32 {
        (self.to_count + self.cc_count + self.bcc_count) as u32
    }
}

impl MessageState {
    pub fn is_terminal(self) -> bool {
        matches!(self, Self::Accepted | Self::Rejected | Self::Uncertain)
    }
}

#[model]
pub struct SendAttempt {
    pub id: Uuid,
    pub message_id: Uuid,
    pub ordinal: i32,
    pub started_at: Timestamp,
    pub finished_at: Option<Timestamp>,
    pub outcome: Option<AttemptOutcome>,
    pub http_status: Option<i32>,
    pub aws_error_code: Option<String>,
    pub aws_request_id: Option<String>,
    pub ses_message_id: Option<String>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum AttemptOutcome {
    Accepted,
    Rejected,
    Uncertain,
    Throttled,
}

/// A message's content, kept encrypted only until SES has it.
#[model]
pub struct TransientPayload {
    #[key]
    pub message_id: Uuid,
    #[serde(skip)]
    pub content: Encrypted<Payload>,
    pub expires_at: Timestamp,
}

#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize, db::Json)]
pub struct Payload {
    pub from: String,
    pub to: Vec<String>,
    pub cc: Vec<String>,
    pub bcc: Vec<String>,
    pub reply_to: Vec<String>,
    pub subject: String,
    pub html: Option<String>,
    pub text: Option<String>,
    /// Threading headers on inbox replies; the API doesn't set any.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub headers: Vec<(String, String)>,
}

impl Payload {
    pub fn recipients(&self) -> impl Iterator<Item = &String> {
        self.to.iter().chain(&self.cc).chain(&self.bcc)
    }
}
