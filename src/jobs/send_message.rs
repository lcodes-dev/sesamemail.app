use laravel::container::Inject;
use laravel::db;
use laravel::model::{create, update};
use laravel::queue::{Attempt, Queueable, job};
use laravel::str::Uuid;
use laravel::time::SignedDuration;

use crate::models::{
    AttemptOutcome, ConnectionRegion, Message, MessageState, PolicyParameter, RateBucket, SendAttempt, SendingStatus,
    Suppression, TransientPayload, WorkspaceRegion,
};
use crate::services::aws::{OutgoingEmail, SendOutcome, SesGateway, Target};
use crate::services::billing::Billing;

const RATE_WAIT: SignedDuration = SignedDuration::from_secs(1);
const PAUSED_WAIT: SignedDuration = SignedDuration::from_mins(1);
const ORPHAN_AGE: SignedDuration = SignedDuration::from_mins(10);

/// Sends one admitted message to SES, at most once.
#[derive(Queueable)]
pub struct SendMessage {
    pub message_id: Uuid,
}

enum Claim {
    Send(Message),
    Ambiguous(Message),
    Done,
}

#[job(retry_for = 1.days(), max_errors = 3)]
impl SendMessage {
    async fn handle(self, attempt: &Attempt, ses: Inject<dyn SesGateway>) -> laravel::Result<()> {
        let mut message = match claim(self.message_id).await? {
            Claim::Send(message) => message,
            // A run that crashed mid-send may have reached SES, so resending could deliver the email twice.
            Claim::Ambiguous(mut message) => {
                return finish(&mut message, MessageState::Uncertain, Some("recovered_sending_attempt")).await;
            }
            Claim::Done => return Ok(()),
        };

        let workspace = message.workspace().first_or_fail().await?;
        if workspace.sending_status == SendingStatus::Paused {
            return requeue(&mut message, attempt, PAUSED_WAIT).await;
        }
        let Some(payload) = TransientPayload::find(message.id).await? else {
            return reject(&mut message, "payload_expired", None).await;
        };
        let recipients: Vec<&String> = payload
            .content
            .to
            .iter()
            .chain(&payload.content.cc)
            .chain(&payload.content.bcc)
            .collect();
        let suppressed = workspace
            .suppressions()
            .filter(Suppression::email.is_in(recipients.iter().map(|recipient| recipient.as_str())))
            .exists()
            .await?;
        if suppressed {
            return reject(&mut message, "suppressed", None).await;
        }

        let workspace_region = message.workspace_region().first_or_fail().await?;
        let connection_region = workspace_region.connection_region().first_or_fail().await?;
        if !rate_allows(&workspace_region, &connection_region).await? {
            return requeue(&mut message, attempt, RATE_WAIT).await;
        }

        let mut send_attempt = create!(SendAttempt {
            message_id: message.id,
            ordinal: message.send_attempts().count().await? as i32 + 1,
            started_at: laravel::now(),
        })
        .await?;
        let target = Target {
            connection: connection_region.aws_connection_id,
            region: connection_region.region.clone(),
        };
        let email = OutgoingEmail {
            from: payload.content.from.clone(),
            to: payload.content.to.clone(),
            cc: payload.content.cc.clone(),
            bcc: payload.content.bcc.clone(),
            reply_to: payload.content.reply_to.clone(),
            subject: payload.content.subject.clone(),
            html: payload.content.html.clone(),
            text: payload.content.text.clone(),
            configuration_set: workspace_region.config_set.clone().unwrap_or_default(),
            tenant: workspace_region.ses_tenant_name.clone(),
            tags: vec![
                ("sesame_message_id".into(), message.id.to_string()),
                ("sesame_workspace".into(), workspace.slug.clone()),
            ],
        };

        match ses.send_email(&target, &email).await {
            SendOutcome::Accepted { message_id } => {
                update!(send_attempt {
                    finished_at: Some(laravel::now()),
                    outcome: Some(AttemptOutcome::Accepted),
                    ses_message_id: Some(message_id.clone()),
                })
                .await?;
                update!(message {
                    ses_message_id: Some(message_id)
                })
                .await?;
                finish(&mut message, MessageState::Accepted, None).await
            }
            SendOutcome::Throttled => {
                update!(send_attempt {
                    finished_at: Some(laravel::now()),
                    outcome: Some(AttemptOutcome::Throttled)
                })
                .await?;
                let max_retries: i32 = PolicyParameter::current("send.max_throttle_retries").await?;
                if message.throttle_count >= max_retries {
                    return reject(&mut message, "throttled", None).await;
                }
                let throttle_count = message.throttle_count + 1;
                update!(message {
                    throttle_count: throttle_count
                })
                .await?;
                requeue(
                    &mut message,
                    attempt,
                    SignedDuration::from_secs(1 << throttle_count.min(6)),
                )
                .await
            }
            SendOutcome::Rejected { code, .. } => {
                update!(send_attempt {
                    finished_at: Some(laravel::now()),
                    outcome: Some(AttemptOutcome::Rejected),
                    aws_error_code: Some(code.clone()),
                })
                .await?;
                reject(&mut message, "ses_rejected", Some(code)).await
            }
            SendOutcome::AcceptedWithoutId | SendOutcome::ServerError { .. } | SendOutcome::TimedOut => {
                update!(send_attempt {
                    finished_at: Some(laravel::now()),
                    outcome: Some(AttemptOutcome::Uncertain)
                })
                .await?;
                finish(&mut message, MessageState::Uncertain, Some("transport_ambiguous")).await
            }
        }
    }
}

async fn claim(message_id: Uuid) -> laravel::Result<Claim> {
    db::transaction(async |_| {
        let Some(mut message) = Message::query()
            .filter(Message::id.eq(message_id))
            .lock_for_update()
            .first()
            .await?
        else {
            return Ok(Claim::Done);
        };

        Ok(match message.state {
            MessageState::Queued => {
                update!(message {
                    state: MessageState::Sending,
                    claimed_at: Some(laravel::now())
                })
                .await?;
                Claim::Send(message)
            }
            MessageState::Sending => Claim::Ambiguous(message),
            _ => Claim::Done,
        })
    })
    .await
}

async fn rate_allows(
    workspace_region: &WorkspaceRegion,
    connection_region: &ConnectionRegion,
) -> laravel::Result<bool> {
    let fraction: f64 = PolicyParameter::current("send.account_rate_fraction").await?;
    let account_rate = connection_region.max_rate * fraction;
    let workspace_rate = workspace_region.max_rate.unwrap_or(account_rate).min(account_rate);
    let account = format!("send:{}", connection_region.id);
    let workspace = format!("send:{}", workspace_region.id);

    Ok(RateBucket {
        key: &account,
        rate: account_rate,
        burst: account_rate.max(1.0),
    }
    .take()
    .await?
        && RateBucket {
            key: &workspace,
            rate: workspace_rate,
            burst: workspace_rate.max(1.0),
        }
        .take()
        .await?)
}

async fn requeue(message: &mut Message, attempt: &Attempt, delay: SignedDuration) -> laravel::Result<()> {
    update!(message {
        state: MessageState::Queued
    })
    .await?;
    attempt.release(delay);

    Ok(())
}

async fn reject(message: &mut Message, reason: &'static str, code: Option<String>) -> laravel::Result<()> {
    let workspace = message.workspace().first_or_fail().await?;
    let recipients = (message.to_count + message.cc_count + message.bcc_count) as u32;
    laravel::resolve::<dyn Billing>()
        .await?
        .release(&workspace, message.id, recipients)
        .await?;

    let reason = code.map_or_else(|| reason.to_owned(), |code| format!("{reason}:{code}"));
    finish(message, MessageState::Rejected, Some(&reason)).await
}

async fn finish(message: &mut Message, state: MessageState, reason: Option<&str>) -> laravel::Result<()> {
    db::transaction(async |_| {
        update!(message {
            state: state,
            state_reason: reason.map(str::to_owned),
            terminal_at: Some(laravel::now()),
        })
        .await?;
        TransientPayload::query()
            .filter(TransientPayload::message_id.eq(message.id))
            .delete()
            .await?;

        Ok(())
    })
    .await
}

/// Re-dispatches messages whose job was lost between commit and push. Only never-claimed ones: a claimed message
/// still has its job, and a second job would find it `sending` and give up on it as uncertain.
pub async fn requeue_orphans() -> laravel::Result<()> {
    let before = laravel::now().timestamp() - ORPHAN_AGE;
    let orphans = Message::query()
        .filter(
            Message::state.eq(MessageState::Queued) & Message::claimed_at.is_null() & Message::created_at.lt(before),
        )
        .pluck(Message::id)
        .await?;

    for message_id in orphans {
        SendMessage { message_id }.dispatch().await?;
    }

    Ok(())
}

/// A send claimed long ago and never finished may or may not have reached SES, so it's uncertain, never resent.
pub async fn give_up_stale_claims() -> laravel::Result<()> {
    let seconds: i64 = PolicyParameter::current("send.stale_claim_seconds").await?;
    let before = laravel::now().timestamp() - SignedDuration::from_secs(seconds);
    let mut stale = Message::query()
        .filter(Message::state.eq(MessageState::Sending) & Message::claimed_at.lt(before))
        .get()
        .await?;

    for message in &mut stale {
        finish(message, MessageState::Uncertain, Some("recovered_stale_claim")).await?;
    }

    Ok(())
}

pub async fn prune_expired_payloads() -> laravel::Result<()> {
    TransientPayload::query()
        .filter(TransientPayload::expires_at.lt(laravel::now().timestamp()))
        .delete()
        .await
        .map(drop)
}
