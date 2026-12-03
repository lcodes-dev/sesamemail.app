use laravel::crypt::Encrypted;
use laravel::db;
use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::Workspace;

/// An endpoint the workspace posts events to.
#[model(table = "webhook_endpoints")]
pub struct Webhook {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub url: String,
    pub event_types: db::Json<Vec<String>>,
    #[default]
    pub enabled: bool,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[has_many(foreign_key = "endpoint_id")]
    pub deliveries: HasMany<WebhookDelivery>,
}

impl Webhook {
    pub fn wants(&self, event_type: &str) -> bool {
        self.enabled && self.event_types.iter().any(|wanted| wanted == event_type)
    }
}

#[model]
pub struct WebhookSecret {
    #[key]
    pub workspace_id: Uuid,
    #[serde(skip)]
    pub secret: Encrypted<String>,
    #[serde(skip)]
    pub previous_secret: Option<Encrypted<String>>,
    pub previous_expires_at: Option<Timestamp>,
    pub rotated_at: Option<Timestamp>,
}

impl WebhookSecret {
    pub fn generate() -> String {
        format!("whsec_{}", str::random(32))
    }
}

#[model]
pub struct WebhookDelivery {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub endpoint_id: Uuid,
    pub event_id: Option<Uuid>,
    pub event_type: String,
    pub payload: Value,
    pub status: DeliveryStatus,
    #[default]
    pub attempts: i32,
    pub response_code: Option<i32>,
    pub duration_ms: Option<i32>,
    pub last_error: Option<String>,
    pub next_attempt_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub delivered_at: Option<Timestamp>,

    #[belongs_to(foreign_key = "endpoint_id")]
    pub endpoint: BelongsTo<Webhook>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum DeliveryStatus {
    Pending,
    Delivered,
    Failed,
}
