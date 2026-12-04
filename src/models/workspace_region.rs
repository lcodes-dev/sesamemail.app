use laravel::db;
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{ConnectionRegion, Subject, Workspace};
use crate::services::aws::TenantSending;

#[model]
pub struct WorkspaceRegion {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub connection_region_id: Uuid,
    pub region: String,
    pub status: WorkspaceRegionStatus,
    pub config_set: Option<String>,
    pub mktg_config_set: Option<String>,
    pub ses_tenant_name: Option<String>,
    pub ses_tenant_arn: Option<String>,
    pub ses_tenant_aws_status: Option<TenantSending>,
    pub daily_quota: Option<i32>,
    pub max_rate: Option<f64>,
    pub provision_error: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub connection_region: BelongsTo<ConnectionRegion>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum WorkspaceRegionStatus {
    Provisioning,
    Active,
    Review,
    Failed,
}

impl WorkspaceRegion {
    /// Recipients admitted in the last 24 hours: quotas are a true rolling window, not a calendar day.
    pub async fn sent_24h(&self) -> laravel::Result<i64> {
        let region_id = self.id;
        let since = laravel::now().timestamp() - SignedDuration::from_hours(24);

        Ok(db::query!(
            "SELECT COALESCE(SUM(to_count + cc_count + bcc_count), 0)::bigint FROM messages
             WHERE workspace_region_id = {region_id} AND created_at >= {since}"
        )
        .scalar::<i64>()
        .await?
        .unwrap_or(0))
    }

    pub fn subject(&self) -> Subject {
        Subject {
            kind: "workspace_region",
            id: self.id,
        }
    }
}
