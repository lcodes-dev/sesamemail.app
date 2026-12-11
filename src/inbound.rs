use std::time::Duration;

use laravel::cache;
use laravel::container::Inject;
use laravel::db;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::task;
use mail_parser::{MessageParser, MessageRef};
use serde_json::Value;

use crate::actions::conversations;
use crate::models::{
    Attachment, Campaign, ConnectionRegion, Contact, Conversation, ConversationMessage, ConversationStatus, Identity,
    Inbox, MessageKind, Verdicts, WiringStatus,
};
use crate::services::aws::{EventQueue, MailReceiving, QueueMessage, Target};
use crate::webhooks;

const WAIT: Duration = Duration::from_secs(10);
const BATCH: u8 = 10;
const REGIONS_AT_ONCE: usize = 8;
/// Bodies past this are cut; the original stays in the bucket.
const BODY_LIMIT: usize = 1_000_000;

/// The `inbound.ingest` tick: reads received email from every region wired for receiving.
pub async fn poll(queue: Inject<dyn EventQueue>, receiving: Inject<dyn MailReceiving>) -> laravel::Result<()> {
    let regions = ConnectionRegion::query()
        .filter(
            ConnectionRegion::receiving_status.eq(WiringStatus::Ready)
                & ConnectionRegion::inbound_queue_url.is_not_null(),
        )
        .get()
        .await?;

    task::map(regions, REGIONS_AT_ONCE, async |region| {
        let lock = cache::lock(&format!("inbound:{}", region.id), 1.minutes())?;
        lock.get(async || poll_region(&*queue, &*receiving, &region).await)
            .await
            .map(drop)
    })
    .await
    .map(drop)
}

async fn poll_region(
    queue: &dyn EventQueue,
    receiving: &dyn MailReceiving,
    region: &ConnectionRegion,
) -> laravel::Result<()> {
    let target = target_of(region);
    let queue_url = region.inbound_queue_url.clone().unwrap_or_default();

    let mut handled = Vec::new();
    for message in queue.receive(&target, &queue_url, BATCH, WAIT).await? {
        receive(region, &message, receiving).await?;
        handled.push(message.receipt_handle);
    }
    if !handled.is_empty() {
        queue.delete(&target, &queue_url, &handled).await?;
    }

    Ok(())
}

/// One received email, in one transaction: a duplicate SNS delivery is a no-op.
pub async fn receive(
    region: &ConnectionRegion,
    message: &QueueMessage,
    receiving: &dyn MailReceiving,
) -> laravel::Result<()> {
    let Some((sns_id, topic, notification)) = parse(&message.body) else {
        return drop_one("inbound_malformed").await;
    };
    let receipt = &notification["receipt"];
    let (Some(bucket), Some(key)) = (
        receipt["action"]["bucketName"].as_str(),
        receipt["action"]["objectKey"].as_str(),
    ) else {
        return drop_one("inbound_malformed").await;
    };
    // Which workspace mail belongs to comes from our own records, never from the payload...
    if region.inbound_topic_arn.as_deref() != Some(topic.as_str())
        || region.inbound_bucket.as_deref() != Some(bucket)
        || !key.starts_with(&format!("{}/", region.workspace_id))
    {
        return drop_one("inbound_unregistered_source").await;
    }
    if failed(receipt, "virusVerdict") {
        return drop_one("inbound_virus").await;
    }

    let raw = receiving.inbound_object(&target_of(region), bucket, key).await?;
    let Some(email) = MessageParser::new().parse(&raw) else {
        return drop_one("inbound_malformed").await;
    };
    let verdicts = Verdicts {
        spf: failed(receipt, "spfVerdict"),
        dkim: failed(receipt, "dkimVerdict"),
        dmarc: failed(receipt, "dmarcVerdict"),
        spam: failed(receipt, "spamVerdict"),
        virus: false,
    };
    let recipients: Vec<String> = receipt["recipients"]
        .as_array()
        .into_iter()
        .flatten()
        .filter_map(|recipient| recipient.as_str().map(str::to_lowercase))
        .collect();
    let region_id = region.id;
    let now = laravel::now().timestamp();

    let opened = db::transaction(async |_| {
        let mut opened = Vec::new();
        let inserted = db::query!(
            "INSERT INTO inbound_receipts (sns_message_id, connection_region_id, received_at)
             VALUES ({sns_id}, {region_id}, {now}) ON CONFLICT DO NOTHING"
        )
        .update()
        .await?;
        if inserted == 0 {
            return Ok(opened);
        }

        let mut delivered = false;
        for recipient in &recipients {
            let Some((mut inbox, token)) = addressed(region.workspace_id, recipient).await? else {
                continue;
            };
            delivered = true;
            update!(inbox {
                last_email_at: Some(now),
            })
            .await?;
            if confirms_forward(&mut inbox, &email.root()).await? {
                continue;
            }
            if let Some(conversation) = store(&inbox, token, &email.root(), &verdicts, key).await? {
                opened.push((conversation, inbox));
            }
        }
        if !delivered {
            drop_one("inbound_unknown_address").await?;
        }

        Ok(opened)
    })
    .await?;

    if !automatic(&email.root()) {
        for (mut conversation, inbox) in opened {
            if let Err(error) = conversations::auto_reply(&mut conversation, &inbox).await {
                tracing::warn!(conversation = %conversation.id, %error, "automatic reply wasn't sent");
            }
        }
    }

    Ok(())
}

/// Mail that a machine sent, which an automatic reply must never answer, or two auto-responders loop.
fn automatic(email: &MessageRef<'_>) -> bool {
    let headers = email.headers();
    let header = |name: &str| {
        headers
            .value(name)
            .and_then(|value| value.as_text())
            .map(|value| value.trim().to_lowercase())
    };
    let from = email
        .from()
        .and_then(|from| from.first())
        .and_then(|mailbox| mailbox.address())
        .unwrap_or_default()
        .to_lowercase();

    header("Auto-Submitted").is_some_and(|value| value != "no")
        || header("Precedence").is_some_and(|value| ["bulk", "list", "junk"].contains(&value.as_str()))
        || headers.contains("List-Id")
        || ["noreply", "no-reply", "mailer-daemon", "postmaster"]
            .iter()
            .any(|marker| from.starts_with(marker))
}

/// `support+c1042@in.acme.io`: where an answer to something we sent comes back, and what it belongs to.
pub async fn reply_address(inbox: &Inbox, domain: &Identity, token: Token) -> laravel::Result<String> {
    Ok(format!(
        "{}+{}@{}",
        inbox.local_part,
        token.tag(),
        domain.reply_domain().await?
    ))
}

/// What a plus-address token points at: replies carry their conversation, campaign sends their campaign.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Token {
    Conversation(i32),
    Campaign(Uuid),
}

impl Token {
    pub fn parse(value: &str) -> Option<Token> {
        if let Some(number) = value.strip_prefix('c') {
            return number.parse().ok().map(Token::Conversation);
        }
        value.strip_prefix('k')?.parse().ok().map(Token::Campaign)
    }

    pub fn tag(&self) -> String {
        match self {
            Token::Conversation(number) => format!("c{number}"),
            Token::Campaign(id) => format!("k{id}"),
        }
    }
}

/// `support+c1042@in.acme.io` is the Support inbox at acme.io, about conversation #1042.
async fn addressed(workspace_id: Uuid, recipient: &str) -> laravel::Result<Option<(Inbox, Option<Token>)>> {
    let Some((local, receiving_domain)) = recipient.rsplit_once('@') else {
        return Ok(None);
    };
    let (local_part, token) = match local.split_once('+') {
        Some((local_part, token)) => (local_part, Token::parse(token)),
        None => (local, None),
    };

    let Some(identity) = inbound_domain(workspace_id, receiving_domain).await? else {
        return Ok(None);
    };
    let inbox = Inbox::first_where(Inbox::identity_id.eq(identity.id) & Inbox::local_part.eq(local_part)).await?;

    Ok(inbox.map(|inbox| (inbox, token)))
}

/// The domain whose inboxes mail to `receiving_domain` is for: itself when it receives directly, or the domain an
/// `in.` sub-domain was set up for.
async fn inbound_domain(workspace_id: Uuid, receiving_domain: &str) -> laravel::Result<Option<Identity>> {
    let domain =
        |name: &str| Identity::workspace_id.eq(workspace_id) & Identity::name.eq(name) & Identity::receiving.eq(false);

    if let Some(direct) = Identity::first_where(domain(receiving_domain) & Identity::receives_directly.eq(true)).await?
    {
        return Ok(Some(direct));
    }
    let Some(name) = receiving_domain.strip_prefix("in.") else {
        return Ok(None);
    };
    let sub_domain = Identity::first_where(
        Identity::workspace_id.eq(workspace_id) & Identity::name.eq(receiving_domain) & Identity::receiving.eq(true),
    )
    .await?;
    if sub_domain.is_none() {
        return Ok(None);
    }

    Identity::first_where(domain(name)).await
}

/// Gmail and Outlook confirm a new forward by emailing the address it forwards to: that's Sesame, so the code
/// and link are kept for the owner to finish the forward here.
async fn confirms_forward(inbox: &mut Inbox, email: &MessageRef<'_>) -> laravel::Result<bool> {
    if inbox.forward_confirmed_at.is_some() || !inbox.forwarded {
        return Ok(false);
    }
    let from = email
        .from()
        .and_then(|from| from.first())
        .and_then(|mailbox| mailbox.address())
        .unwrap_or_default()
        .to_lowercase();
    let subject = email.subject().unwrap_or_default().to_lowercase();
    let from_provider = ["google.com", "microsoft.com", "outlook.com"]
        .iter()
        .any(|provider| from.ends_with(&format!("@{provider}")) || from.ends_with(&format!(".{provider}")));
    if !from_provider || !subject.contains("confirm") {
        return Ok(false);
    }

    let text = email.body_text(0).unwrap_or_default();
    update!(inbox {
        forward_code: confirmation_code(&format!("{subject} {text}")),
        forward_link: text
            .split_whitespace()
            .find(|word| word.starts_with("https://"))
            .map(str::to_owned),
    })
    .await?;

    Ok(true)
}

fn confirmation_code(text: &str) -> Option<String> {
    text.split(|c: char| !c.is_ascii_digit())
        .find(|digits| (6..=10).contains(&digits.len()))
        .map(str::to_owned)
}

async fn store(
    inbox: &Inbox,
    token: Option<Token>,
    email: &MessageRef<'_>,
    verdicts: &Verdicts,
    raw_key: &str,
) -> laravel::Result<Option<Conversation>> {
    let sender = email.from().and_then(|from| from.first());
    let from_email = sender
        .and_then(|mailbox| mailbox.address())
        .unwrap_or_default()
        .to_lowercase();
    let from_name = sender.and_then(|mailbox| mailbox.name()).map(str::to_owned);
    let subject = email.subject().unwrap_or("(no subject)").to_owned();
    let message_id = email.message_id().map(str::to_owned);
    let in_reply_to = email.in_reply_to().and_then(|ids| ids.first()).map(str::to_owned);
    let references: Vec<String> = email
        .references()
        .map(|ids| ids.iter().map(str::to_owned).collect())
        .unwrap_or_default();

    let existing = threaded(inbox, token, in_reply_to.iter().chain(&references)).await?;
    let campaign = match token {
        Some(Token::Campaign(id)) => {
            Campaign::first_where(Campaign::id.eq(id) & Campaign::workspace_id.eq(inbox.workspace_id)).await?
        }
        _ => None,
    };
    let now = laravel::now().timestamp();
    let text = email.body_text(0).unwrap_or_default();
    let preview = Conversation::preview_of(&text);
    let (conversation, created) = match existing {
        Some(mut conversation) => {
            let status = match conversation.status {
                ConversationStatus::Spam => ConversationStatus::Spam,
                _ => ConversationStatus::Open,
            };
            update!(conversation {
                status: status,
                preview: preview,
                last_from_us: false,
                last_message_at: now,
            })
            .await?;
            (conversation, false)
        }
        None => {
            let contact = contact_for(inbox.workspace_id, &from_email, from_name.as_deref()).await?;
            let conversation = create!(Conversation {
                workspace_id: inbox.workspace_id,
                inbox_id: inbox.id,
                number: Conversation::next_number(inbox.workspace_id).await?,
                subject: subject.clone(),
                status: if verdicts.spam {
                    ConversationStatus::Spam
                } else {
                    ConversationStatus::Open
                },
                contact_id: contact.map(|contact| contact.id),
                campaign_id: campaign.map(|campaign| campaign.id),
                customer_email: from_email.clone(),
                customer_name: from_name.clone(),
                preview: preview,
                last_message_at: now,
            })
            .await?;
            (conversation, true)
        }
    };

    let html = email.body_html(0).map(|html| sanitize(&html));
    let stored = create!(ConversationMessage {
        conversation_id: conversation.id,
        workspace_id: inbox.workspace_id,
        kind: MessageKind::Inbound,
        from_email: from_email,
        from_name: from_name,
        to_addresses: db::Json(addresses(email.to())),
        cc_addresses: db::Json(addresses(email.cc())),
        subject: subject,
        text: truncate(&text),
        html: html.map(|html| truncate(&html)),
        message_id_header: message_id,
        in_reply_to: in_reply_to,
        references: (!references.is_empty()).then(|| references.join(" ")),
        verdicts: db::Json(verdicts.clone()),
        attachments: db::Json(attachments(email)),
        raw_key: Some(raw_key.to_owned()),
    })
    .await?;

    let workspace = inbox.workspace().first_or_fail().await?;
    if created {
        webhooks::notify(&workspace, "conversation.created", None, conversation.webhook_data()).await?;
    }
    webhooks::notify(&workspace, "inbound.received", None, stored.webhook_data(&conversation)).await?;

    Ok((created && conversation.status != ConversationStatus::Spam).then_some(conversation))
}

/// A reply belongs to the conversation its token names, else to the one whose message it answers.
async fn threaded<'a>(
    inbox: &Inbox,
    token: Option<Token>,
    ids: impl Iterator<Item = &'a String>,
) -> laravel::Result<Option<Conversation>> {
    if let Some(Token::Conversation(number)) = token {
        let found = Conversation::first_where(
            Conversation::workspace_id.eq(inbox.workspace_id) & Conversation::number.eq(number),
        )
        .await?;
        if found.is_some() {
            return Ok(found);
        }
    }

    let ids: Vec<&String> = ids.collect();
    if ids.is_empty() {
        return Ok(None);
    }
    let Some(answered) = ConversationMessage::query()
        .filter(
            ConversationMessage::workspace_id.eq(inbox.workspace_id)
                & ConversationMessage::message_id_header.is_in(ids),
        )
        .first()
        .await?
    else {
        return Ok(None);
    };

    Conversation::find(answered.conversation_id).await
}

/// Who wrote in is matched to the audience, and added to it without joining any list when they're new.
async fn contact_for(workspace_id: Uuid, email: &str, name: Option<&str>) -> laravel::Result<Option<Contact>> {
    if email.is_empty() {
        return Ok(None);
    }
    if let Some(contact) =
        Contact::first_where(Contact::workspace_id.eq(workspace_id) & Contact::email.eq(email)).await?
    {
        return Ok(Some(contact));
    }

    create!(Contact {
        workspace_id: workspace_id,
        email: email,
        name: name.map(str::to_owned),
    })
    .await
    .map(Some)
}

fn attachments(email: &MessageRef<'_>) -> Vec<Attachment> {
    email
        .attachments()
        .map(|part| Attachment {
            filename: part.attachment_name().unwrap_or("attachment").to_owned(),
            content_type: part
                .content_type()
                .map(|content_type| match content_type.subtype() {
                    Some(subtype) => format!("{}/{subtype}", content_type.ctype()),
                    None => content_type.ctype().to_owned(),
                })
                .unwrap_or_else(|| "application/octet-stream".to_owned()),
            size: part.decoded_len() as i64,
        })
        .collect()
}

fn addresses(list: Option<mail_parser::AddressList<'_>>) -> Vec<String> {
    list.map(|list| {
        list.mailboxes()
            .filter_map(|mailbox| mailbox.address().map(str::to_lowercase))
            .collect()
    })
    .unwrap_or_default()
}

/// Remote images stay blocked until someone asks for them, so only `cid:` and data images are kept as sources.
pub fn sanitize(html: &str) -> String {
    ammonia::Builder::default()
        .url_schemes(["http", "https", "mailto", "cid", "data"].into())
        .link_rel(Some("noopener noreferrer"))
        .clean(html)
        .to_string()
}

fn truncate(text: &str) -> String {
    if text.len() <= BODY_LIMIT {
        return text.to_owned();
    }
    let mut end = BODY_LIMIT;
    while !text.is_char_boundary(end) {
        end -= 1;
    }

    text[..end].to_owned()
}

fn target_of(region: &ConnectionRegion) -> Target {
    Target {
        connection: region.aws_connection_id,
        region: region.region.clone(),
    }
}

fn failed(receipt: &Value, verdict: &str) -> bool {
    receipt[verdict]["status"].as_str() == Some("FAIL")
}

fn parse(body: &str) -> Option<(String, String, Value)> {
    let envelope: Value = serde_json::from_str(body).ok()?;
    let notification: Value = serde_json::from_str(envelope["Message"].as_str()?).ok()?;

    Some((
        envelope["MessageId"].as_str()?.to_owned(),
        envelope["TopicArn"].as_str()?.to_owned(),
        notification,
    ))
}

async fn drop_one(reason: &str) -> laravel::Result<()> {
    let day = laravel::time::today();

    db::query!(
        "INSERT INTO ingest_drops (day, reason, count) VALUES ({day}, {reason}, 1)
         ON CONFLICT (day, reason) DO UPDATE SET count = ingest_drops.count + 1"
    )
    .statement()
    .await
    .map(drop)
}

impl Conversation {
    pub fn webhook_data(&self) -> Value {
        serde_json::json!({
            "id": self.id,
            "number": self.number,
            "inbox_id": self.inbox_id,
            "subject": self.subject,
            "status": self.status,
            "priority": self.priority,
            "customer_email": self.customer_email,
            "assignee_id": self.assignee_id,
        })
    }
}

impl ConversationMessage {
    pub fn webhook_data(&self, conversation: &Conversation) -> Value {
        serde_json::json!({
            "id": self.id,
            "conversation_id": conversation.id,
            "conversation_number": conversation.number,
            "from": self.from_email,
            "to": self.to_addresses.0,
            "subject": self.subject,
            "text": self.text,
            "attachments": self.attachments.0,
        })
    }
}
