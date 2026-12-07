use laravel::db;
use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::storage;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{PersonalAccessToken, User, Workspace};

#[model]
pub struct Template {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub name: String,
    pub slug: String,
    pub kind: TemplateKind,
    pub draft_version_id: Option<Uuid>,
    pub approved_version_id: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[has_many]
    pub versions: HasMany<TemplateVersion>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum TemplateKind {
    Marketing,
    Transactional,
}

/// Every save is a new version; a version never changes once written.
#[model]
pub struct TemplateVersion {
    pub id: Uuid,
    pub template_id: Uuid,
    pub workspace_id: Uuid,
    pub number: i32,
    pub subject: String,
    pub html: String,
    pub text: Option<String>,
    pub created_by_user: Option<Uuid>,
    pub created_by_token: Option<Uuid>,
    pub source: VersionSource,
    pub note: Option<String>,
    #[default]
    pub lint: db::Json<Vec<LintIssue>>,
    pub created_at: Timestamp,

    #[belongs_to(foreign_key = "created_by_user")]
    pub author: BelongsTo<Option<User>>,
    #[belongs_to(foreign_key = "created_by_token")]
    pub token: BelongsTo<Option<PersonalAccessToken>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum VersionSource {
    Ui,
    Mcp,
    Api,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct LintIssue {
    pub level: LintLevel,
    pub message: String,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum LintLevel {
    Error,
    Warning,
}

impl TemplateVersion {
    pub fn has_errors(&self) -> bool {
        self.lint.0.iter().any(|issue| issue.level == LintLevel::Error)
    }
}

#[model]
pub struct TemplateApproval {
    pub id: Uuid,
    pub template_id: Uuid,
    pub template_version_id: Uuid,
    pub approved_by: Option<Uuid>,
    pub created_at: Timestamp,
}

/// An image uploaded for templates. Stored once per workspace however many times it's uploaded.
#[model]
pub struct TemplateAsset {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub path: String,
    pub filename: String,
    pub content_type: String,
    pub bytes: i64,
    #[serde(skip)]
    pub sha256: String,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
}

impl TemplateAsset {
    /// Assets are linked from emails, so they live on a disk the internet can read.
    pub const DISK: &str = "public";

    pub async fn url(&self) -> laravel::Result<String> {
        storage::disk(Self::DISK)?.url(&self.path).await
    }
}
