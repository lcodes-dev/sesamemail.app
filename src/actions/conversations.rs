use laravel::db;
use laravel::model::{create, update};
use laravel::time::SignedDuration;

use crate::actions::sending::{self, Admitted, Origin, Outgoing};
use crate::inbound::{self, Token};
use crate::models::{
    Conversation, ConversationMessage, ConversationStatus, Inbox, MessageKind, Payload, User, Workspace,
};

/// Who a reply is from: a member, or the inbox itself for its automatic reply.
pub enum Author<'a> {
    Member(&'a User),
    AutoReply,
}

/// Sends a reply to the customer through the inbox's domain, threaded so their answer comes back here.
pub async fn reply(
    conversation: &mut Conversation,
    author: Author<'_>,
    body: &str,
) -> laravel::Result<ConversationMessage> {
    let inbox = conversation.inbox().first_or_fail().await?;
    let domain = inbox.identity().first_or_fail().await?;
    let workspace = Workspace::find_or_fail(conversation.workspace_id).await?;
    let answered = conversation
        .messages()
        .filter(ConversationMessage::kind.eq(MessageKind::Inbound))
        .order_by(ConversationMessage::created_at.desc())
        .first()
        .await?;

    let address = inbox.address(&domain.name);
    let text = match (&author, &inbox.signature) {
        (Author::Member(_), Some(signature)) if !signature.trim().is_empty() => format!("{body}\n\n{signature}"),
        _ => body.to_owned(),
    };
    let subject = if conversation.subject.to_lowercase().starts_with("re:") {
        conversation.subject.clone()
    } else {
        format!("Re: {}", conversation.subject)
    };
    let payload = Payload {
        from: format!("{} <{address}>", inbox.name),
        to: vec![conversation.customer_email.clone()],
        reply_to: vec![inbound::reply_address(
            &inbox,
            &domain.name,
            Token::Conversation(conversation.number),
        )],
        subject: subject.clone(),
        text: Some(text.clone()),
        headers: threading(answered.as_ref(), &author),
        ..Payload::default()
    };
    let outgoing = Outgoing {
        payload,
        region: Some(domain.region.clone()),
        client_ref: None,
    };
    let (Admitted::Created(message) | Admitted::Existing(message)) =
        sending::admit(&workspace, Origin::Inbox, outgoing, None).await?;

    let (author_id, author_label) = match author {
        Author::Member(user) => (Some(user.id), user.name.clone()),
        Author::AutoReply => (None, "Automatic reply".to_owned()),
    };
    let stored = create!(ConversationMessage {
        conversation_id: conversation.id,
        workspace_id: conversation.workspace_id,
        kind: MessageKind::Outbound,
        author_id: author_id,
        author_label: Some(author_label),
        from_email: address,
        from_name: Some(inbox.name.clone()),
        to_addresses: db::Json(vec![conversation.customer_email.clone()]),
        cc_addresses: db::Json(Vec::<String>::new()),
        subject: subject,
        text: text,
        verdicts: db::Json(Default::default()),
        attachments: db::Json(Vec::new()),
        message_id: Some(message.id),
    })
    .await?;

    let Some(user_id) = author_id else {
        return Ok(stored);
    };
    let status = match conversation.status {
        ConversationStatus::Open => ConversationStatus::Waiting,
        status => status,
    };
    update!(conversation {
        status: status,
        assignee_id: conversation.assignee_id.or(Some(user_id)),
        preview: Conversation::preview_of(body),
        last_from_us: true,
        last_message_at: laravel::now().timestamp(),
    })
    .await?;

    Ok(stored)
}

/// Leaves a note only the team sees.
pub async fn note(conversation: &Conversation, user: &User, body: &str) -> laravel::Result<ConversationMessage> {
    create!(ConversationMessage {
        conversation_id: conversation.id,
        workspace_id: conversation.workspace_id,
        kind: MessageKind::Note,
        author_id: Some(user.id),
        author_label: Some(user.name.clone()),
        from_email: user.email.clone(),
        from_name: Some(user.name.clone()),
        to_addresses: db::Json(Vec::<String>::new()),
        cc_addresses: db::Json(Vec::<String>::new()),
        subject: conversation.subject.clone(),
        text: body,
        verdicts: db::Json(Default::default()),
        attachments: db::Json(Vec::new()),
    })
    .await
}

/// The inbox's automatic reply to a new conversation, at most once an hour per customer.
pub async fn auto_reply(conversation: &mut Conversation, inbox: &Inbox) -> laravel::Result<()> {
    let Some(text) = inbox.auto_reply_text.as_deref().filter(|_| inbox.auto_reply) else {
        return Ok(());
    };
    let (inbox_id, customer) = (inbox.id, &conversation.customer_email);
    let since = laravel::now().timestamp() - SignedDuration::from_hours(1);
    let answered_lately = db::query!(
        "SELECT EXISTS (
             SELECT 1 FROM conversation_messages
             JOIN conversations ON conversations.id = conversation_messages.conversation_id
             WHERE conversations.inbox_id = {inbox_id} AND conversations.customer_email = {customer}
               AND conversation_messages.kind = 'outbound' AND conversation_messages.author_id IS NULL
               AND conversation_messages.created_at > {since})"
    )
    .scalar::<bool>()
    .await?;
    if answered_lately == Some(true) {
        return Ok(());
    }
    let body = text.replace("{{conversation.number}}", &conversation.number.to_string());

    reply(conversation, Author::AutoReply, &body).await.map(drop)
}

fn threading(answered: Option<&ConversationMessage>, author: &Author<'_>) -> Vec<(String, String)> {
    let mut headers = Vec::new();
    if let Some(id) = answered.and_then(|message| message.message_id_header.as_deref()) {
        let references =
            answered
                .and_then(|message| message.references.as_deref())
                .map_or(format!("<{id}>"), |earlier| {
                    let earlier = earlier
                        .split_whitespace()
                        .map(|reference| format!("<{reference}>"))
                        .collect::<Vec<_>>()
                        .join(" ");
                    format!("{earlier} <{id}>")
                });
        headers.push(("In-Reply-To".to_owned(), format!("<{id}>")));
        headers.push(("References".to_owned(), references));
    }
    if matches!(author, Author::AutoReply) {
        headers.push(("Auto-Submitted".to_owned(), "auto-replied".to_owned()));
    }

    headers
}
