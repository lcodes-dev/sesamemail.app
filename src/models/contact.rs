use laravel::db;
use laravel::model::{BelongsTo, BelongsToMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};

use crate::models::{ContactList, ListMember, Workspace};

#[model]
pub struct Contact {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub email: String,
    pub name: Option<String>,
    #[default]
    pub attributes: db::Json<Map<String, Value>>,
    #[default]
    pub status: ContactStatus,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to_many(related_join_key = "list_id")]
    pub lists: BelongsToMany<ContactList, ListMember>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ContactStatus {
    #[default]
    Active,
    Bounced,
    Complained,
}

/// Proof of how a contact joined or left a list. Rows are only ever added.
#[model]
pub struct ConsentRecord {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub contact_id: Uuid,
    pub list_id: Option<Uuid>,
    pub kind: ConsentKind,
    pub ip: Option<String>,
    pub user_agent: Option<String>,
    pub detail: Option<Value>,
    pub created_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ConsentKind {
    Form,
    Api,
    ImportAttested,
    Confirmed,
    Unsubscribed,
    Admin,
}
