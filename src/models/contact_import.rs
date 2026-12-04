use laravel::model::model;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

#[model]
pub struct ContactImport {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub list_id: Uuid,
    pub filename: String,
    pub attested: bool,
    pub status: ImportStatus,
    #[default]
    pub total: i32,
    #[default]
    pub imported: i32,
    #[default]
    pub updated: i32,
    #[default]
    pub invalid: i32,
    #[default]
    pub duplicates: i32,
    #[default]
    pub suppressed: i32,
    pub error: Option<String>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
    pub finished_at: Option<Timestamp>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ImportStatus {
    Queued,
    Running,
    Done,
    Failed,
}

impl ContactImport {
    /// Where the uploaded file waits for the job; it's deleted once the import ends.
    pub fn path(&self) -> String {
        format!("imports/{}.csv", self.id)
    }
}
