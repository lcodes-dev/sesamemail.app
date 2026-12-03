use laravel::db;
use laravel::errors::Status;
use laravel::model::create;
use laravel::time::SignedDuration;
use serde_json::{Value, json};

use crate::jobs::SendMessage;
use crate::models::{
    ApiKey, ConnectionRegion, Identity, IdentityKind, IdentityStatus, Message, MessageState, Payload, PolicyParameter,
    RegionStatus, Scope, SendingStatus, Source, Suppression, TransientPayload, WiringStatus, Workspace,
    WorkspaceRegion, WorkspaceRegionStatus, hash_token,
};
use crate::services::billing::{Admit, Billing};

const SIMULATOR_DOMAIN: &str = "simulator.amazonses.com";

/// A send that Sesame refuses, named after the gate that refused it.
#[derive(Debug, thiserror::Error, Status)]
pub enum SendError {
    #[error("This key doesn't allow that. Check its access on the API keys page.")]
    #[status(403)]
    Scope,
    #[error("This workspace is suspended.")]
    #[status(403)]
    WorkspaceSuspended,
    #[error("{0}")]
    #[status(422)]
    Validation(String),
    #[error("{0}")]
    #[status(422)]
    Sender(String),
    #[error("{0}")]
    #[status(409)]
    Region(String),
    #[error("This region is in the SES sandbox, so it can only send to verified addresses.")]
    #[status(422)]
    Sandbox { recipients: Vec<String> },
    #[error("{message}")]
    #[status(402)]
    Billing { code: &'static str, message: String },
    #[error("This would go over the region's 24-hour sending quota.")]
    #[status(429)]
    Quota,
    #[error("Some recipients are on the suppression list.")]
    #[status(422)]
    Suppressed { recipients: Vec<String> },
    #[error("This idempotency key was already used for a different request.")]
    #[status(409)]
    IdempotencyConflict,
}

impl SendError {
    pub fn code(&self) -> &'static str {
        match self {
            Self::Scope => "scope",
            Self::WorkspaceSuspended => "workspace_suspended",
            Self::Validation(_) => "validation",
            Self::Sender(_) => "sender",
            Self::Region(_) => "region",
            Self::Sandbox { .. } => "sandbox",
            Self::Billing { code, .. } => code,
            Self::Quota => "quota",
            Self::Suppressed { .. } => "suppression",
            Self::IdempotencyConflict => "idempotency_conflict",
        }
    }

    pub fn details(&self) -> Value {
        match self {
            Self::Sandbox { recipients } => json!({ "recipients": recipients }),
            Self::Suppressed { recipients } => json!({ "suppressed": recipients }),
            _ => json!({}),
        }
    }
}

pub struct Outgoing {
    pub payload: Payload,
    pub region: Option<String>,
    pub client_ref: Option<String>,
}

pub enum Admitted {
    Created(Message),
    Existing(Message),
}

/// Who asked for a send: an API key, or a member's test send from the app.
pub enum Origin<'a> {
    Api(&'a ApiKey),
    Test,
}

/// Runs every admission gate and, if all pass, stores the message and its content in one transaction.
pub async fn admit(
    workspace: &Workspace,
    origin: Origin<'_>,
    outgoing: Outgoing,
    idempotency_key: Option<&str>,
) -> laravel::Result<Admitted> {
    let (source, api_key_id) = match origin {
        Origin::Api(key) if !key.can(Scope::Send) => return Err(SendError::Scope.into()),
        Origin::Api(key) => (Source::Api, Some(key.id)),
        Origin::Test => (Source::Test, None),
    };
    let request_digest = hash_token(&serde_json::to_string(&(&outgoing.payload, &outgoing.region))?);
    let idempotency_key_digest = idempotency_key.map(hash_token);

    if let Some(existing) = replayed(workspace, idempotency_key_digest.as_deref(), &request_digest).await? {
        return Ok(Admitted::Existing(existing));
    }

    if workspace.sending_status == SendingStatus::Suspended {
        return Err(SendError::WorkspaceSuspended.into());
    }

    let payload = outgoing.payload;
    validate(&payload).await?;
    let from = address_of(&payload.from)?;
    let (identity, workspace_region, connection_region) = sender(workspace, &from, outgoing.region).await?;
    usable(&workspace_region, &connection_region)?;
    let recipients: Vec<&String> = payload.to.iter().chain(&payload.cc).chain(&payload.bcc).collect();
    sandbox(&connection_region, &recipients).await?;
    quota(&workspace_region, &connection_region, recipients.len()).await?;
    suppressed(workspace, &recipients).await?;

    let message = db::transaction(async |_| {
        let message = create!(Message {
            workspace_id: workspace.id,
            workspace_region_id: workspace_region.id,
            identity_id: Some(identity.id),
            region: workspace_region.region.clone(),
            source: source,
            api_key_id: api_key_id,
            idempotency_key_digest: idempotency_key_digest.clone(),
            request_digest: request_digest.clone(),
            from_address: from.clone(),
            to_count: payload.to.len() as i32,
            cc_count: payload.cc.len() as i32,
            bcc_count: payload.bcc.len() as i32,
            recipients_preview: preview(&recipients),
            client_ref: outgoing.client_ref.clone(),
            state: MessageState::Queued,
        })
        .await?;

        let billing = laravel::resolve::<dyn Billing>().await?;
        if let Admit::Deny { code, message } = billing.admit(workspace, message.id, recipients.len() as u32).await? {
            return Err(SendError::Billing { code, message }.into());
        }

        let ttl: i64 = PolicyParameter::current("send.payload_ttl_seconds").await?;
        create!(TransientPayload {
            message_id: message.id,
            content: payload.clone(),
            expires_at: laravel::now().timestamp() + SignedDuration::from_secs(ttl),
        })
        .await?;
        count_accepted(&message, recipients.len()).await?;
        SendMessage { message_id: message.id }.dispatch().await?;

        Ok(message)
    })
    .await;

    match message {
        Ok(message) => Ok(Admitted::Created(message)),
        // A concurrent request with the same key won the insert, so answer as it did.
        Err(error) => match replayed(workspace, idempotency_key_digest.as_deref(), &request_digest).await? {
            Some(existing) => Ok(Admitted::Existing(existing)),
            None => Err(error),
        },
    }
}

async fn replayed(
    workspace: &Workspace,
    idempotency_key_digest: Option<&str>,
    request_digest: &str,
) -> laravel::Result<Option<Message>> {
    let Some(digest) = idempotency_key_digest else {
        return Ok(None);
    };
    let Some(existing) = workspace
        .messages()
        .filter(Message::idempotency_key_digest.eq(digest))
        .first()
        .await?
    else {
        return Ok(None);
    };

    if existing.request_digest != request_digest {
        return Err(SendError::IdempotencyConflict.into());
    }

    Ok(Some(existing))
}

async fn validate(payload: &Payload) -> laravel::Result<()> {
    if payload.html.is_none() && payload.text.is_none() {
        return Err(SendError::Validation("Add an html or text body.".into()).into());
    }

    let recipients = payload.to.len() + payload.cc.len() + payload.bcc.len();
    let max_recipients: usize = PolicyParameter::current("send.max_recipients").await?;
    if recipients > max_recipients {
        return Err(SendError::Validation(format!("A send can have at most {max_recipients} recipients.")).into());
    }

    let max_bytes: usize = PolicyParameter::current("send.max_bytes").await?;
    if serde_json::to_vec(payload)?.len() > max_bytes {
        return Err(SendError::Validation(format!("A send can be at most {max_bytes} bytes.")).into());
    }

    Ok(())
}

/// The verified identity that may send as `from`: the exact address, or its domain.
async fn sender(
    workspace: &Workspace,
    from: &str,
    region: Option<String>,
) -> laravel::Result<(Identity, WorkspaceRegion, ConnectionRegion)> {
    let domain = from.rsplit_once('@').map(|(_, domain)| domain).unwrap_or_default();
    let mut identities = workspace
        .identities()
        .filter(
            Identity::status.eq(IdentityStatus::Verified)
                & ((Identity::kind.eq(IdentityKind::Email) & Identity::name.eq(from))
                    | (Identity::kind.eq(IdentityKind::Domain) & Identity::name.eq(domain))),
        )
        .get()
        .await?;

    if let Some(region) = &region {
        identities.retain(|identity| &identity.region == region);
    }
    identities.sort_by_key(|identity| identity.region != workspace.home_region);

    let Some(identity) = identities.into_iter().next() else {
        let message = match region {
            Some(region) => format!("{from} isn't a verified sender in {region}."),
            None => format!("{from} isn't a verified sender of this workspace."),
        };
        return Err(SendError::Sender(message).into());
    };

    let workspace_region = identity.workspace_region().first_or_fail().await?;
    let connection_region = workspace_region.connection_region().first_or_fail().await?;

    Ok((identity, workspace_region, connection_region))
}

fn usable(workspace_region: &WorkspaceRegion, connection_region: &ConnectionRegion) -> Result<(), SendError> {
    let region = &workspace_region.region;
    let reason = if workspace_region.status != WorkspaceRegionStatus::Active {
        "isn't set up for this workspace yet"
    } else if !matches!(
        connection_region.status,
        RegionStatus::Sandbox | RegionStatus::Review | RegionStatus::Production
    ) || connection_region.wiring_status != WiringStatus::Ready
    {
        "isn't ready to send yet"
    } else if connection_region.enforcement_status.as_deref() == Some("SHUTDOWN") || !connection_region.sending_enabled
    {
        "has sending turned off by AWS"
    } else {
        return Ok(());
    };

    Err(SendError::Region(format!("{region} {reason}.")))
}

async fn sandbox(connection_region: &ConnectionRegion, recipients: &[&String]) -> laravel::Result<()> {
    if connection_region.status == RegionStatus::Production {
        return Ok(());
    }

    let verified: Vec<(IdentityKind, String)> = Identity::query()
        .filter(
            Identity::aws_connection_id.eq(connection_region.aws_connection_id)
                & Identity::region.eq(&connection_region.region)
                & Identity::status.eq(IdentityStatus::Verified),
        )
        .get()
        .await?
        .into_iter()
        .map(|identity| (identity.kind, identity.name))
        .collect();
    let allowed = |recipient: &str| {
        let domain = recipient.rsplit_once('@').map(|(_, domain)| domain).unwrap_or_default();
        domain == SIMULATOR_DOMAIN
            || verified.iter().any(|(kind, name)| match kind {
                IdentityKind::Email => name == recipient,
                IdentityKind::Domain => name == domain,
            })
    };

    let refused: Vec<String> = recipients
        .iter()
        .filter(|recipient| !allowed(recipient))
        .map(|recipient| recipient.to_string())
        .collect();
    if refused.is_empty() {
        Ok(())
    } else {
        Err(SendError::Sandbox { recipients: refused }.into())
    }
}

async fn quota(
    workspace_region: &WorkspaceRegion,
    connection_region: &ConnectionRegion,
    sends: usize,
) -> laravel::Result<()> {
    if connection_region.sent_24h + sends as f64 > connection_region.max_24h {
        return Err(SendError::Quota.into());
    }

    if let Some(daily_quota) = workspace_region.daily_quota {
        let (region_id, since) = (
            workspace_region.id,
            laravel::now().timestamp() - SignedDuration::from_hours(24),
        );
        let sent = db::query!(
            "SELECT COALESCE(SUM(to_count + cc_count + bcc_count), 0)::bigint FROM messages
             WHERE workspace_region_id = {region_id} AND created_at >= {since}"
        )
        .scalar::<i64>()
        .await?
        .unwrap_or(0);
        if sent + sends as i64 > i64::from(daily_quota) {
            return Err(SendError::Quota.into());
        }
    }

    Ok(())
}

async fn suppressed(workspace: &Workspace, recipients: &[&String]) -> laravel::Result<()> {
    let found = workspace
        .suppressions()
        .filter(Suppression::email.is_in(recipients.iter().map(|recipient| recipient.as_str())))
        .pluck(Suppression::email)
        .await?;

    if found.is_empty() {
        Ok(())
    } else {
        Err(SendError::Suppressed { recipients: found }.into())
    }
}

async fn count_accepted(message: &Message, sends: usize) -> laravel::Result<()> {
    let (workspace_id, region, day, sends) = (
        message.workspace_id,
        &message.region,
        laravel::time::today(),
        sends as i64,
    );

    db::query!(
        "INSERT INTO usage_daily (workspace_id, region, day, metric, count)
         VALUES ({workspace_id}, {region}, {day}, 'accepted', {sends})
         ON CONFLICT (workspace_id, region, day, metric) DO UPDATE SET count = usage_daily.count + {sends}"
    )
    .statement()
    .await
    .map(drop)
}

/// The bare address of a From value such as `Acme <hello@acme.io>`.
fn address_of(from: &str) -> Result<String, SendError> {
    let address = match from.rsplit_once('<') {
        Some((_, rest)) => rest.strip_suffix('>').unwrap_or(rest),
        None => from,
    }
    .trim()
    .to_lowercase();

    match address.split_once('@') {
        Some((local, domain)) if !local.is_empty() && domain.contains('.') && !address.contains(' ') => Ok(address),
        _ => Err(SendError::Validation(format!("{from} isn't a valid From address."))),
    }
}

fn preview(recipients: &[&String]) -> String {
    match recipients {
        [] => String::new(),
        [only] => only.to_string(),
        [first, rest @ ..] => format!("{first} and {} more", rest.len()),
    }
}
