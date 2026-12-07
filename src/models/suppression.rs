use laravel::db;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Workspace;

/// How an address came to be suppressed: the event that caused it, or who added it and why.
#[derive(Default)]
pub struct Origin {
    pub detail: Option<String>,
    pub email_event_id: Option<Uuid>,
    pub created_by: Option<Uuid>,
    pub note: Option<String>,
}

/// SES's mailbox simulator: its bounces and complaints are tests, never real addresses to suppress.
pub const SIMULATOR_DOMAIN: &str = "simulator.amazonses.com";

#[model]
pub struct Suppression {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub email: String,
    pub reason: SuppressionReason,
    pub source: Option<String>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
    /// Why the receiving side refused, such as "Mailbox doesn't exist".
    pub detail: Option<String>,
    pub email_event_id: Option<Uuid>,
    pub note: Option<String>,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SuppressionReason {
    Bounce,
    Complaint,
    Manual,
}

impl Suppression {
    /// Suppressing an address twice keeps the first reason.
    pub async fn add(
        workspace_id: Uuid,
        email: &str,
        reason: SuppressionReason,
        source: &str,
        origin: Origin,
    ) -> laravel::Result<()> {
        let (id, email, now) = (laravel::str::uuid7(), email.to_lowercase(), laravel::now().timestamp());
        let Origin {
            detail,
            email_event_id,
            created_by,
            note,
        } = origin;

        db::query!(
            "INSERT INTO suppressions
                 (id, workspace_id, email, reason, source, detail, email_event_id, created_by, note, created_at)
             VALUES ({id}, {workspace_id}, {email}, {reason}, {source}, {detail}, {email_event_id}, {created_by},
                     {note}, {now})
             ON CONFLICT (workspace_id, email) DO NOTHING"
        )
        .statement()
        .await
        .map(drop)
    }
}
