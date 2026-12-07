use laravel::crypt::Encrypted;
use laravel::db;
use laravel::model::{BelongsTo, HasMany, create, model, update};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::{SignedDuration, Timestamp};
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

    /// Each endpoint with the deliveries of the last day that it hasn't accepted yet.
    pub async fn health(workspace_id: Uuid) -> laravel::Result<Vec<EndpointHealth>> {
        let since = laravel::now().timestamp() - SignedDuration::from_hours(24);
        let delivered = DeliveryStatus::Delivered;

        db::query!(
            "SELECT webhook_endpoints.id, webhook_endpoints.url, webhook_endpoints.event_types, webhook_endpoints.enabled,
                    COUNT(webhook_deliveries.id) FILTER (
                        WHERE webhook_deliveries.status <> {delivered} AND webhook_deliveries.attempts > 0
                    ) AS waiting,
                    MIN(webhook_deliveries.created_at) FILTER (
                        WHERE webhook_deliveries.status <> {delivered} AND webhook_deliveries.attempts > 0
                    ) AS waiting_since,
                    (SELECT response_code FROM webhook_deliveries latest
                     WHERE latest.endpoint_id = webhook_endpoints.id AND latest.attempts > 0
                     ORDER BY latest.created_at DESC LIMIT 1) AS last_code,
                    MAX(webhook_deliveries.created_at) AS last_attempt_at
             FROM webhook_endpoints
             LEFT JOIN webhook_deliveries ON webhook_deliveries.endpoint_id = webhook_endpoints.id
                 AND webhook_deliveries.created_at >= {since}
             WHERE webhook_endpoints.workspace_id = {workspace_id}
             GROUP BY webhook_endpoints.id
             ORDER BY webhook_endpoints.created_at"
        )
        .select_as::<EndpointHealth>()
        .await
    }

    pub async fn failing_count(workspace_id: Uuid) -> laravel::Result<usize> {
        Ok(Self::health(workspace_id)
            .await?
            .iter()
            .filter(|endpoint| endpoint.failing())
            .count())
    }
}

#[derive(Serialize, db::FromRow)]
pub struct EndpointHealth {
    pub id: Uuid,
    pub url: String,
    pub event_types: db::Json<Vec<String>>,
    pub enabled: bool,
    pub waiting: i64,
    pub waiting_since: Option<Timestamp>,
    pub last_code: Option<i32>,
    pub last_attempt_at: Option<Timestamp>,
}

impl EndpointHealth {
    pub fn failing(&self) -> bool {
        self.enabled && self.waiting > 0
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

/// After a rotation the old secret keeps signing too, so receivers have a day to switch.
const ROTATION_OVERLAP: SignedDuration = SignedDuration::from_hours(24);

impl WebhookSecret {
    /// The workspace's secret, created the first time anyone asks for it.
    pub async fn of(workspace_id: Uuid) -> laravel::Result<Self> {
        WebhookSecret::first_or_create(
            WebhookSecret::workspace_id.eq(workspace_id),
            create!(WebhookSecret { secret: generate(), .. }),
        )
        .await
    }

    /// Replaces the secret and returns the new one, which is shown once.
    pub async fn rotate(workspace_id: Uuid) -> laravel::Result<()> {
        let mut secret = Self::of(workspace_id).await?;
        let (fresh, previous) = (generate(), secret.secret.to_string());
        let now = laravel::now().timestamp();

        update!(secret {
            secret: fresh,
            previous_secret: Some(previous),
            previous_expires_at: Some(now + ROTATION_OVERLAP),
            rotated_at: Some(now),
        })
        .await
        .map(drop)
    }

    /// Every secret that signs right now: the current one, and the previous one during the overlap.
    pub fn signing(&self) -> Vec<String> {
        let mut secrets = vec![self.secret.to_string()];
        if let (Some(previous), Some(expires_at)) = (&self.previous_secret, self.previous_expires_at)
            && laravel::now().timestamp() < expires_at
        {
            secrets.push(previous.to_string());
        }

        secrets
    }
}

fn generate() -> String {
    format!("whsec_{}", str::random(32))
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
