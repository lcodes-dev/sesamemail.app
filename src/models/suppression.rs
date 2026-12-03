use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Workspace;

#[model]
pub struct Suppression {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub email: String,
    pub reason: SuppressionReason,
    pub source: Option<String>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,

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
