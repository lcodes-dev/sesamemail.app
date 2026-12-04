use std::net::IpAddr;

use laravel::model::{create, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::models::Impersonation;

#[model]
pub struct AuditLog {
    pub id: Uuid,
    pub workspace_id: Option<Uuid>,
    pub actor_type: ActorType,
    pub actor_id: Option<Uuid>,
    pub action: String,
    pub target_type: Option<String>,
    pub target_id: Option<String>,
    pub ip: Option<IpAddr>,
    pub summary: Value,
    pub created_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ActorType {
    User,
    ApiKey,
    Token,
    System,
    PlatformAdmin,
}

pub struct Audit {
    pub actor: (ActorType, Option<Uuid>),
    pub action: &'static str,
    pub workspace_id: Option<Uuid>,
    pub target: Option<(&'static str, String)>,
    pub ip: Option<IpAddr>,
    pub summary: Value,
}

impl Audit {
    pub fn new(actor: (ActorType, Option<Uuid>), action: &'static str) -> Self {
        Self {
            actor,
            action,
            workspace_id: None,
            target: None,
            ip: None,
            summary: Value::Object(Default::default()),
        }
    }

    pub async fn record(self) -> laravel::Result<AuditLog> {
        let (mut actor_type, actor_id) = self.actor;
        if actor_type == ActorType::User
            && Impersonation::current().is_some_and(|impersonation| Some(impersonation.admin_id) == actor_id)
        {
            actor_type = ActorType::PlatformAdmin;
        }
        let (target_type, target_id) = self.target.unzip();

        create!(AuditLog {
            workspace_id: self.workspace_id,
            actor_type: actor_type,
            actor_id: actor_id,
            action: self.action,
            target_type: target_type,
            target_id: target_id,
            ip: self.ip,
            summary: redact(self.summary),
            created_at: laravel::now(),
        })
        .await
    }
}

const SECRET_KEYS: [&str; 5] = ["password", "secret", "token", "api_key", "access_key"];

fn redact(value: Value) -> Value {
    match value {
        Value::Object(map) => Value::Object(
            map.into_iter()
                .map(|(key, value)| {
                    let secret = SECRET_KEYS.iter().any(|secret| key.to_lowercase().contains(secret));
                    (
                        key,
                        if secret {
                            Value::String("[redacted]".into())
                        } else {
                            redact(value)
                        },
                    )
                })
                .collect(),
        ),
        Value::Array(items) => Value::Array(items.into_iter().map(redact).collect()),
        other => other,
    }
}
