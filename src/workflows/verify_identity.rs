use laravel::container::Inject;
use laravel::db;
use laravel::model::{create, update};
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use laravel::workflow::{self, Run, Token, workflow};
use serde::{Deserialize, Serialize};

use crate::models::{
    AwsConnection, DnsRecord, ExpectedRecord, Identity, IdentityKind, IdentityStatus, PolicyParameter, RecordPurpose,
    RecordStatus,
};
use crate::services::aws::{DkimStatus, SesGateway, THROTTLED_STEP_TRIES, step_error};
use crate::services::dns::Dns;
use crate::workflows::{backoff, failure_message};

#[derive(Queueable)]
pub struct VerifyIdentity {
    pub identity_id: Uuid,
}

/// Delivering to this token is "Check DNS now": the run checks at once instead of finishing its wait.
pub fn check_now(identity_id: Uuid) -> Token<()> {
    Token::new(format!("identity.{identity_id}.checks"))
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
enum Check {
    Done,
    Waiting,
}

#[workflow(name = "identity.verify")]
impl VerifyIdentity {
    async fn handle(self, run: &Run, ses: Inject<dyn SesGateway>, dns: Inject<dyn Dns>) -> laravel::Result<()> {
        run.step("create identity", self.create_identity(&*ses))
            .tries(THROTTLED_STEP_TRIES)
            .await?;
        run.step("set mail from", self.set_mail_from(&*ses))
            .tries(THROTTLED_STEP_TRIES)
            .await?;

        let mut checks = run.inbox_for(check_now(self.identity_id));
        let mut attempt = 0;
        loop {
            let check = run
                .step(format!("check {attempt}"), self.check(&*ses, &*dns, attempt))
                .tries(THROTTLED_STEP_TRIES)
                .await?;
            if check == Check::Done {
                return Ok(());
            }

            checks.next().timeout(pace(attempt)).await?;
            attempt += 1;
        }
    }

    async fn failed(self, error: &laravel::Error) -> laravel::Result<()> {
        let Some(mut identity) = Identity::find(self.identity_id).await? else {
            return Ok(());
        };

        update!(identity {
            status: IdentityStatus::Failed,
            last_error: Some(failure_message(error)),
            next_check_at: None::<Timestamp>,
        })
        .await
        .map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!("identity.verify.{}", self.identity_id)
    }

    async fn create_identity(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let Some(mut identity) = Identity::find(self.identity_id).await? else {
            return Ok(());
        };
        let target = identity.target();
        let Some(configuration_set) = identity.connection_region().first_or_fail().await?.config_set else {
            return Err(workflow::fatal(laravel::Error::msg(format!(
                "{} isn't wired yet",
                identity.region
            ))));
        };

        if identity.imported {
            return import(identity, ses).await;
        }

        let created = ses
            .create_email_identity(&target, &identity.name, Some(&configuration_set))
            .await
            .map_err(step_error)?;
        // Deleted while SES was creating it: the delete may have landed first, so undo the create.
        if Identity::find(identity.id).await?.is_none() {
            return ses
                .delete_email_identity(&target, &identity.name)
                .await
                .map_err(step_error);
        }
        if created.configuration_set.as_deref() != Some(configuration_set.as_str()) {
            ses.put_identity_configuration_set(&target, &identity.name, &configuration_set)
                .await
                .map_err(step_error)?;
        }

        if identity.kind == IdentityKind::Domain {
            let records = match identity.receiving {
                true => ExpectedRecord::for_receiving,
                false => ExpectedRecord::for_domain,
            };
            let expected = records(
                &identity.name,
                &identity.region,
                &created.dkim_tokens,
                &created.dkim_zone,
            );
            db::transaction(async |_| {
                identity.dns_records().delete().await?;
                for record in expected {
                    create!(DnsRecord {
                        identity_id: identity.id,
                        purpose: record.purpose,
                        record_type: record.record_type,
                        host: record.host,
                        value: record.value,
                        priority: record.priority,
                        status: RecordStatus::Pending,
                    })
                    .await?;
                }
                Ok(())
            })
            .await?;
        }

        let account_id = AwsConnection::find_or_fail(identity.aws_connection_id)
            .await?
            .account_id;
        update!(identity {
            status: IdentityStatus::Verifying,
            account_id: account_id,
            dkim_status: Some(created.dkim_status),
        })
        .await
        .map(drop)
    }

    async fn set_mail_from(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let Some(mut identity) = Identity::find(self.identity_id).await? else {
            return Ok(());
        };
        if identity.kind != IdentityKind::Domain || identity.imported || identity.receiving {
            return Ok(());
        }
        let mail_from = Identity::mail_from_for(&identity.name);

        ses.put_mail_from(&identity.target(), &identity.name, &mail_from)
            .await
            .map_err(step_error)?;

        update!(identity {
            mail_from_domain: Some(mail_from),
        })
        .await
        .map(drop)
    }

    async fn check(&self, ses: &dyn SesGateway, dns: &dyn Dns, attempt: i32) -> laravel::Result<Check> {
        let Some(mut identity) = Identity::find(self.identity_id).await? else {
            return Ok(Check::Done);
        };
        let now = laravel::now().timestamp();

        let dns_ready = match identity.kind {
            IdentityKind::Domain if !identity.imported => check_records(&identity, dns, now).await?,
            _ => true,
        };
        if !dns_ready && !ses_poll_due(&identity, now).await? {
            return waiting(identity, attempt, now).await;
        }

        let Some(found) = ses
            .email_identity(&identity.target(), &identity.name)
            .await
            .map_err(step_error)?
        else {
            return Err(workflow::fatal(laravel::Error::msg(
                "the identity was deleted in SES; delete it here and add it again",
            )));
        };
        if found.dkim_status == DkimStatus::Failed {
            return Err(workflow::fatal(laravel::Error::msg(
                "SES couldn't find the DNS records; check them at your DNS provider and run the check again",
            )));
        }

        let status = if found.verified {
            IdentityStatus::Verified
        } else {
            identity.status
        };
        update!(identity {
            status: status,
            verified_at: found.verified.then_some(now),
            dkim_status: Some(found.dkim_status),
            mail_from_status: found.mail_from_status,
            ses_checked_at: Some(now),
            next_check_at: None::<Timestamp>,
        })
        .await?;

        if found.verified {
            return Ok(Check::Done);
        }

        waiting(identity, attempt, now).await
    }
}

/// An identity already in SES stays as its owner set it up: Sesame only reads its status, and sends name the
/// configuration set themselves.
async fn import(mut identity: Identity, ses: &dyn SesGateway) -> laravel::Result<()> {
    let Some(found) = ses
        .email_identity(&identity.target(), &identity.name)
        .await
        .map_err(step_error)?
    else {
        return Err(workflow::fatal(laravel::Error::msg(
            "the identity was deleted in SES; delete it here and add it again",
        )));
    };
    let account_id = AwsConnection::find_or_fail(identity.aws_connection_id)
        .await?
        .account_id;

    update!(identity {
        status: IdentityStatus::Verifying,
        account_id: account_id,
        dkim_status: Some(found.dkim_status),
        mail_from_domain: found.mail_from_domain,
    })
    .await
    .map(drop)
}

async fn check_records(identity: &Identity, dns: &dyn Dns, now: Timestamp) -> laravel::Result<bool> {
    let mut ready = true;

    for mut record in identity.dns_records().get().await? {
        // A resolver hiccup on the customer's side is a miss, not a reason to fail verification.
        let answers = dns.lookup(record.record_type, &record.host).await.unwrap_or_default();
        let satisfied = record.expected().satisfied_by(&answers);
        // DKIM decides verification; the rest improve deliverability but SES verifies without them...
        ready &= satisfied || record.purpose != RecordPurpose::Dkim;

        update!(record {
            status: if satisfied {
                RecordStatus::Verified
            } else {
                RecordStatus::Pending
            },
            checked_at: Some(now),
        })
        .await?;
    }

    Ok(ready)
}

/// People usually publish records within minutes of adding a domain, so check often at first and back off later.
fn pace(attempt: i32) -> SignedDuration {
    const QUICK_CHECKS: i32 = 60;

    match attempt < QUICK_CHECKS {
        true => SignedDuration::from_secs(30),
        false => backoff(attempt - QUICK_CHECKS),
    }
}

async fn ses_poll_due(identity: &Identity, now: Timestamp) -> laravel::Result<bool> {
    let Some(checked) = identity.ses_checked_at else {
        return Ok(true);
    };
    let hours: i64 = PolicyParameter::current("identity.ses_poll_hours").await?;

    Ok(now.duration_since(checked) >= SignedDuration::from_hours(hours))
}

async fn waiting(mut identity: Identity, attempt: i32, now: Timestamp) -> laravel::Result<Check> {
    if now >= identity.verify_deadline_at {
        return Err(workflow::fatal(laravel::Error::msg(
            "the DNS records weren't found in time; check them at your DNS provider and run the check again",
        )));
    }

    update!(identity {
        check_attempts: attempt + 1,
        next_check_at: Some(now + pace(attempt)),
    })
    .await?;

    Ok(Check::Waiting)
}
