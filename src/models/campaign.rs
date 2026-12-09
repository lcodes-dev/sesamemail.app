use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{ContactList, TemplateVersion, Workspace};

#[model]
pub struct Campaign {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub name: String,
    pub status: CampaignStatus,
    pub list_id: Uuid,
    pub template_version_id: Uuid,
    pub from_address: String,
    pub identity_id: Option<Uuid>,
    /// The inbox that collects replies; without one they go to the From address.
    pub reply_inbox_id: Option<Uuid>,
    pub region: String,
    pub subject_override: Option<String>,
    pub scheduled_at: Option<Timestamp>,
    #[default]
    pub rate: f64,
    #[default]
    pub total: i32,
    #[default]
    pub sent: i32,
    #[default]
    pub failed: i32,
    #[default]
    pub uncertain: i32,
    pub started_at: Option<Timestamp>,
    pub completed_at: Option<Timestamp>,
    pub paused_by: Option<Uuid>,
    pub pause_reason: Option<String>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to(foreign_key = "list_id")]
    pub list: BelongsTo<ContactList>,
    #[belongs_to]
    pub template_version: BelongsTo<TemplateVersion>,
    #[has_many]
    pub recipients: HasMany<CampaignRecipient>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum CampaignStatus {
    #[default]
    Draft,
    Scheduled,
    Sending,
    Paused,
    Completed,
    Cancelled,
}

#[model]
pub struct CampaignRecipient {
    pub id: Uuid,
    pub campaign_id: Uuid,
    pub workspace_id: Uuid,
    pub contact_id: Uuid,
    pub email: String,
    pub status: RecipientStatus,
    #[default]
    pub attempts: i32,
    pub next_attempt_at: Option<Timestamp>,
    pub last_error: Option<String>,
    pub ses_message_id: Option<String>,
    pub sent_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RecipientStatus {
    Queued,
    Sending,
    Sent,
    Failed,
    Uncertain,
    Skipped,
    Cancelled,
}
