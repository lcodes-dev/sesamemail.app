pub mod attachments;
pub mod notes;
pub mod replies;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::json;

use crate::models::{
    Contact, Conversation, ConversationMessage, ConversationStatus, Inbox, InboxPolicy, Membership, Priority,
    SavedReply, User, Workspace,
};
use crate::webhooks;

/// A change to one of status, priority or assignee; the others stay as they are.
#[laravel::input]
#[validate(authorize(InboxPolicy::work, route("workspace")))]
pub struct ChangeConversation {
    status: Option<ConversationStatus>,
    priority: Option<Priority>,
    assignee_id: Option<Uuid>,
    unassign: Option<bool>,
}

#[derive(Serialize, db::FromRow)]
struct SentEmail {
    ses_message_id: String,
    subject: Option<String>,
    sent_at: Timestamp,
    #[db(json)]
    events: Vec<String>,
}

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    conversation: Conversation,
) -> laravel::Result<Page> {
    user.authorize(InboxPolicy::work, &workspace).await?;

    let inbox = conversation.inbox().with(Inbox::identity).first_or_fail().await?;
    let messages = conversation
        .messages()
        .order_by(ConversationMessage::created_at.asc())
        .get()
        .await?;
    let members: Vec<_> = workspace
        .memberships()
        .with(Membership::user)
        .order_by(Membership::created_at.asc())
        .get()
        .await?
        .into_iter()
        .map(|membership| json!({ "id": membership.user.id, "name": membership.user.name }))
        .collect();
    let previous = Conversation::query()
        .filter(
            Conversation::workspace_id.eq(workspace.id)
                & Conversation::customer_email.eq(&conversation.customer_email)
                & Conversation::id.ne(conversation.id),
        )
        .order_by(Conversation::last_message_at.desc())
        .limit(5)
        .get()
        .await?;

    Ok(inertia::render(
        "conversations/Show",
        props! {
            inbox => json!({
                "id": inbox.id,
                "name": inbox.name,
                "address": inbox.address(&inbox.identity.name),
                "signature": inbox.signature,
            }),
            messages,
            members,
            contact => contact(&conversation).await?,
            sent => sent_to(&workspace, &conversation.customer_email).await?,
            previous,
            saved_replies => SavedReply::query()
                .filter(SavedReply::workspace_id.eq(workspace.id))
                .order_by(SavedReply::name.asc())
                .get()
                .await?,
            conversation,
        },
    ))
}

pub async fn update(
    workspace: Workspace,
    mut conversation: Conversation,
    Valid(form): Valid<ChangeConversation>,
) -> laravel::Result<Redirect> {
    let assignee_id = match (form.unassign.unwrap_or_default(), form.assignee_id) {
        (true, _) => None,
        (false, Some(user_id)) => {
            if Membership::role_of(workspace.id, user_id).await?.is_none() {
                return Err(laravel::abort(422));
            }
            Some(user_id)
        }
        (false, None) => conversation.assignee_id,
    };

    update!(conversation {
        status: form.status.unwrap_or(conversation.status),
        priority: form.priority.unwrap_or(conversation.priority),
        assignee_id: assignee_id,
    })
    .await?;
    webhooks::notify(&workspace, "conversation.updated", None, conversation.webhook_data()).await?;

    Ok(Redirect::back())
}

/// Who wrote in, as the audience knows them.
async fn contact(conversation: &Conversation) -> laravel::Result<Option<serde_json::Value>> {
    let Some(contact_id) = conversation.contact_id else {
        return Ok(None);
    };
    let Some(contact) = Contact::query()
        .filter(Contact::id.eq(contact_id))
        .with(Contact::lists)
        .first()
        .await?
    else {
        return Ok(None);
    };

    Ok(Some(json!({
        "id": contact.id,
        "email": contact.email,
        "name": contact.name,
        "status": contact.status,
        "since": contact.created_at,
        "lists": contact.lists.iter().map(|list| &list.name).collect::<Vec<_>>(),
    })))
}

/// The last emails the workspace sent this address, with what happened to each.
async fn sent_to(workspace: &Workspace, email: &str) -> laravel::Result<Vec<SentEmail>> {
    let workspace_id = workspace.id;

    db::query!(
        "SELECT email_events.ses_message_id,
                COALESCE(MAX(campaigns.name), MAX(email_events.payload->'mail'->'commonHeaders'->>'subject')) AS subject,
                MIN(email_events.occurred_at) AS sent_at,
                JSONB_AGG(DISTINCT email_events.event_type) AS events
         FROM email_events
         LEFT JOIN campaigns ON campaigns.id = email_events.campaign_id
         WHERE email_events.workspace_id = {workspace_id} AND email_events.recipient = {email}
         GROUP BY email_events.ses_message_id
         ORDER BY sent_at DESC
         LIMIT 5"
    )
    .select_as::<SentEmail>()
    .await
}
