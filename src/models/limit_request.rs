use laravel::auth::{Access, policy};
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Membership, Role, User, Workspace, WorkspaceMode};

#[model]
pub struct LimitRequest {
    pub id: Uuid,
    #[default]
    pub number: i64,
    pub workspace_id: Uuid,
    pub region: String,
    pub kind: LimitRequestKind,
    pub current_quota: i32,
    pub requested_quota: i32,
    pub use_case: String,
    pub status: LimitRequestStatus,
    pub decided_by: Option<Uuid>,
    pub decided_at: Option<Timestamp>,
    pub decision_note: Option<String>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum LimitRequestKind {
    LeaveSandbox,
    Increase,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum LimitRequestStatus {
    Pending,
    Approved,
    Denied,
}

impl LimitRequest {
    pub fn reference(&self) -> String {
        format!("REQ-{:04}", self.number)
    }
}

pub struct LimitRequestPolicy;

#[policy]
impl LimitRequestPolicy {
    pub async fn create(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        if workspace.mode != WorkspaceMode::Tenant {
            return Ok(Access::deny_as_not_found());
        }

        Ok(match Membership::active(workspace.id, user.id).await? {
            Some(membership) if matches!(membership.role, Role::Owner | Role::Admin) => Access::allow(),
            Some(_) => Access::deny("Only workspace owners and admins can ask for higher limits."),
            None => Access::deny_as_not_found(),
        })
    }
}
