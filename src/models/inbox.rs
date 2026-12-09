use laravel::auth::{Access, policy};
use laravel::db;
use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Campaign, Contact, Identity, Membership, Role, User, Workspace};

/// An address people write to, such as support@acme.io, whose email lands in the app for the whole team.
#[model]
pub struct Inbox {
    pub id: Uuid,
    pub workspace_id: Uuid,
    /// The domain the address is at; Sesame receives it at the domain's `in.` sub-domain.
    pub identity_id: Uuid,
    pub name: String,
    pub local_part: String,
    /// The address already gets email elsewhere, which forwards a copy to Sesame.
    #[default]
    pub forwarded: bool,
    pub signature: Option<String>,
    #[default]
    pub auto_reply: bool,
    pub auto_reply_text: Option<String>,
    /// What the forwarding provider sent to confirm the forward, so the owner can finish it here.
    pub forward_code: Option<String>,
    pub forward_link: Option<String>,
    /// When someone said they'd set up the forward in their current email.
    pub forward_set_up_at: Option<Timestamp>,
    pub forward_confirmed_at: Option<Timestamp>,
    pub last_email_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub identity: BelongsTo<Identity>,
    #[has_many]
    pub conversations: HasMany<Conversation>,
}

#[model]
pub struct Conversation {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub inbox_id: Uuid,
    pub number: i32,
    pub subject: String,
    #[default]
    pub status: ConversationStatus,
    #[default]
    pub priority: Priority,
    pub assignee_id: Option<Uuid>,
    pub contact_id: Option<Uuid>,
    /// Set when the conversation started as a reply to a campaign.
    pub campaign_id: Option<Uuid>,
    pub customer_email: String,
    pub customer_name: Option<String>,
    /// The start of the latest message, for the list.
    #[default]
    pub preview: String,
    /// The latest message was ours, so the customer has the next word.
    #[default]
    pub last_from_us: bool,
    pub last_message_at: Timestamp,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub inbox: BelongsTo<Inbox>,
    #[belongs_to(foreign_key = "assignee_id")]
    pub assignee: BelongsTo<Option<User>>,
    #[belongs_to]
    pub contact: BelongsTo<Option<Contact>>,
    #[belongs_to]
    pub campaign: BelongsTo<Option<Campaign>>,
    #[has_many]
    pub messages: HasMany<ConversationMessage>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ConversationStatus {
    #[default]
    Open,
    /// Answered, until the customer writes back.
    Waiting,
    Closed,
    Spam,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, PartialOrd, Ord, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Priority {
    #[default]
    None,
    Low,
    Medium,
    High,
    Urgent,
}

#[model]
pub struct ConversationMessage {
    pub id: Uuid,
    pub conversation_id: Uuid,
    pub workspace_id: Uuid,
    pub kind: MessageKind,
    pub author_id: Option<Uuid>,
    /// Who wrote a note or draft that no member did, such as Claude.
    pub author_label: Option<String>,
    pub from_email: String,
    pub from_name: Option<String>,
    pub to_addresses: db::Json<Vec<String>>,
    #[default]
    pub cc_addresses: db::Json<Vec<String>>,
    pub subject: String,
    pub text: String,
    pub html: Option<String>,
    #[serde(skip)]
    pub message_id_header: Option<String>,
    #[serde(skip)]
    pub in_reply_to: Option<String>,
    #[serde(skip)]
    pub references: Option<String>,
    #[default]
    pub verdicts: db::Json<Verdicts>,
    #[default]
    pub attachments: db::Json<Vec<Attachment>>,
    #[serde(skip)]
    pub raw_key: Option<String>,
    pub message_id: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub conversation: BelongsTo<Conversation>,
    #[belongs_to(foreign_key = "author_id")]
    pub author: BelongsTo<Option<User>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MessageKind {
    Inbound,
    Outbound,
    Note,
    /// A reply an AI app wrote, waiting for a person to send it.
    Draft,
}

/// The checks SES ran on a received email: only failures are worth showing.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct Verdicts {
    pub spf: bool,
    pub dkim: bool,
    pub dmarc: bool,
    pub spam: bool,
    pub virus: bool,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Attachment {
    pub filename: String,
    pub content_type: String,
    pub size: i64,
}

#[model]
pub struct SavedReply {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub name: String,
    pub body: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
}

impl Inbox {
    pub fn address(&self, domain: &str) -> String {
        format!("{}@{domain}", self.local_part)
    }

    /// Where SES receives the inbox's email.
    pub fn receiving_address(&self, domain: &str) -> String {
        format!("{}@{}", self.local_part, Identity::receiving_for(domain))
    }
}

impl Conversation {
    pub fn preview_of(text: &str) -> String {
        text.split_whitespace()
            .collect::<Vec<_>>()
            .join(" ")
            .chars()
            .take(200)
            .collect()
    }

    /// Open conversations that are the member's to answer: theirs, or nobody's yet.
    pub async fn waiting_on(workspace: &Workspace, user: &User) -> laravel::Result<u64> {
        Conversation::query()
            .filter(
                Conversation::workspace_id.eq(workspace.id)
                    & Conversation::status.eq(ConversationStatus::Open)
                    & (Conversation::assignee_id.is_null() | Conversation::assignee_id.eq(user.id)),
            )
            .count()
            .await
    }

    /// The workspace's next conversation number, counted per workspace like #1042.
    pub async fn next_number(workspace_id: Uuid) -> laravel::Result<i32> {
        let number = db::query!(
            "UPDATE workspaces SET conversation_count = conversation_count + 1 WHERE id = {workspace_id}
             RETURNING conversation_count"
        )
        .scalar::<i32>()
        .await?;

        number.ok_or_else(|| laravel::Error::msg("the workspace is gone"))
    }
}

/// Working conversations is for every member; creating and changing inboxes is for those who run the sending setup.
pub struct InboxPolicy;

#[policy]
impl InboxPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner | Role::Admin | Role::Developer) => Access::allow(),
            Some(_) => Access::deny("Only owners, admins and developers can add or change inboxes."),
            None => Access::deny_as_not_found(),
        })
    }

    pub async fn work(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(_) => Access::allow(),
            None => Access::deny_as_not_found(),
        })
    }
}
