use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{AwsConnection, WorkspaceRegion};

#[model]
pub struct ConnectionRegion {
    pub id: Uuid,
    pub aws_connection_id: Uuid,
    pub region: String,
    pub status: RegionStatus,
    pub wiring_status: WiringStatus,
    pub wiring_error: Option<String>,
    pub topic_arn: Option<String>,
    pub queue_url: Option<String>,
    pub queue_arn: Option<String>,
    pub subscription_arn: Option<String>,
    pub enforcement_status: Option<String>,
    #[default]
    pub sending_enabled: bool,
    #[default]
    pub max_24h: f64,
    #[default]
    pub max_rate: f64,
    #[default]
    pub sent_24h: f64,
    pub quota_checked_at: Option<Timestamp>,
    pub pa_mail_type: Option<String>,
    pub pa_website_url: Option<String>,
    pub pa_use_case: Option<String>,
    pub pa_case_id: Option<String>,
    pub pa_review_status: Option<String>,
    pub pa_requested_at: Option<Timestamp>,
    pub tenants_supported: Option<bool>,
    pub last_event_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub aws_connection: BelongsTo<AwsConnection>,
    #[has_many]
    pub workspace_regions: HasMany<WorkspaceRegion>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RegionStatus {
    Enabling,
    Sandbox,
    Review,
    Production,
    Failed,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum WiringStatus {
    Pending,
    Ready,
    Failed,
}
