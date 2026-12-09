use laravel::http::Download;
use laravel::prelude::*;
use laravel::str::Uuid;
use mail_parser::MessageParser;

use crate::models::{Conversation, ConversationMessage, InboxPolicy, User, Workspace};
use crate::services::aws::{MailReceiving, Target};

#[laravel::query]
pub struct Attachment {
    message: Uuid,
    index: usize,
}

/// An attachment, read back out of the original email in the account's bucket.
pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    conversation: Conversation,
    receiving: Inject<dyn MailReceiving>,
    Query(wanted): Query<Attachment>,
) -> laravel::Result<Download> {
    user.authorize(InboxPolicy::work, &workspace).await?;

    let message = ConversationMessage::first_where(
        ConversationMessage::id.eq(wanted.message) & ConversationMessage::conversation_id.eq(conversation.id),
    )
    .await?
    .ok_or_else(|| laravel::abort(404))?;
    let key = message.raw_key.as_deref().ok_or_else(|| laravel::abort(404))?;
    let domain = conversation
        .inbox()
        .first_or_fail()
        .await?
        .identity()
        .first_or_fail()
        .await?;
    let region = domain.connection_region().first_or_fail().await?;
    let bucket = region.inbound_bucket.as_deref().ok_or_else(|| laravel::abort(404))?;
    let target = Target {
        connection: region.aws_connection_id,
        region: region.region.clone(),
    };

    let raw = receiving.inbound_object(&target, bucket, key).await?;
    let email = MessageParser::new().parse(&raw).ok_or_else(|| laravel::abort(404))?;
    let part = email
        .attachments()
        .nth(wanted.index)
        .ok_or_else(|| laravel::abort(404))?;
    let name = part.attachment_name().unwrap_or("attachment").to_owned();

    Ok(Download::new(name, part.decoded().into_owned()))
}
