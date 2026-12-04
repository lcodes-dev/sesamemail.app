use laravel::model::{BelongsTo, BelongsToMany, join_row, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Contact, Workspace};

#[model]
pub struct ContactList {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub name: String,
    pub description: Option<String>,
    #[default]
    pub double_opt_in: bool,
    pub from_address: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to_many(foreign_join_key = "list_id")]
    pub contacts: BelongsToMany<Contact, ListMember>,
}

/// A contact's place on a list.
#[join_row(table = "list_members")]
pub struct ListMember {
    pub status: MemberStatus,
    pub confirm_sent_at: Option<Timestamp>,
    pub subscribed_at: Option<Timestamp>,
    pub unsubscribed_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MemberStatus {
    Pending,
    Subscribed,
    Unsubscribed,
}
