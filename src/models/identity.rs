use laravel::db::Condition;
use laravel::model::{BelongsTo, HasMany, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{ConnectionRegion, DnsRecord, PolicyParameter, RecordPurpose, RecordStatus, Sender, Workspace};
use crate::services::aws::{DkimStatus, MailFromStatus, Target};

#[model]
pub struct Identity {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub connection_region_id: Uuid,
    pub aws_connection_id: Uuid,
    pub account_id: Option<String>,
    pub region: String,
    pub kind: IdentityKind,
    pub name: String,
    /// Already in SES when it was added: Sesame sends from it but never changes or deletes it in AWS.
    #[default]
    pub imported: bool,
    /// An `in.` sub-domain Sesame receives email at, set up for the domain it's named after.
    #[default]
    pub receiving: bool,
    /// The domain's own MX points at SES, so every address on it reaches Sesame without an `in.` sub-domain.
    #[default]
    pub receives_directly: bool,
    pub status: IdentityStatus,
    pub dkim_status: Option<DkimStatus>,
    pub mail_from_domain: Option<String>,
    pub mail_from_status: Option<MailFromStatus>,
    pub identity_arn: Option<String>,
    pub last_error: Option<String>,
    pub next_check_at: Option<Timestamp>,
    #[default]
    pub check_attempts: i32,
    pub ses_checked_at: Option<Timestamp>,
    pub verify_deadline_at: Timestamp,
    pub verified_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub connection_region: BelongsTo<ConnectionRegion>,
    #[has_many]
    pub dns_records: HasMany<DnsRecord>,
    #[has_many]
    pub senders: HasMany<Sender>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum IdentityKind {
    Domain,
    Email,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum IdentityStatus {
    Pending,
    Verifying,
    Verified,
    Failed,
}

impl Identity {
    /// Verified identities that may send as `address`: the exact address, or its domain.
    pub fn sends_as(address: &str) -> Condition {
        Identity::status.eq(IdentityStatus::Verified)
            & ((Identity::kind.eq(IdentityKind::Email) & Identity::name.eq(address))
                | (Identity::kind.eq(IdentityKind::Domain) & Identity::name.eq(domain_of(address))))
    }

    pub fn target(&self) -> Target {
        Target {
            connection: self.aws_connection_id,
            region: self.region.clone(),
        }
    }

    pub async fn verify_deadline() -> laravel::Result<Timestamp> {
        let hours: i64 = PolicyParameter::current("identity.verify_deadline_hours").await?;

        Ok(laravel::now().timestamp() + SignedDuration::from_hours(hours))
    }

    pub fn mail_from_for(domain: &str) -> String {
        format!("mail.{domain}")
    }

    /// Where Sesame receives a domain's email: a sub-domain only Sesame uses, so the domain's own mail is untouched.
    pub fn receiving_for(domain: &str) -> String {
        format!("in.{domain}")
    }

    /// Where SES receives this domain's inbox email.
    pub fn inbound_domain(&self) -> String {
        match self.receives_directly {
            true => self.name.clone(),
            false => Self::receiving_for(&self.name),
        }
    }

    /// Where answers to this domain's email come back. A directly receiving domain only gets them once its own MX
    /// points at SES: until then they'd bounce, so they keep coming through the `in.` sub-domain.
    pub async fn reply_domain(&self) -> laravel::Result<String> {
        let ready = self.receives_directly
            && self
                .dns_records()
                .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx) & DnsRecord::status.eq(RecordStatus::Verified))
                .exists()
                .await?;

        Ok(match ready {
            true => self.name.clone(),
            false => Self::receiving_for(&self.name),
        })
    }

    /// What the workspace can send from: each domain with the addresses already in use there, and each single address.
    pub async fn sender_options(workspace: &Workspace) -> laravel::Result<Vec<SenderOption>> {
        let identities = workspace
            .identities()
            .filter(Identity::receiving.eq(false))
            .with(Identity::senders)
            .order_by(Identity::name.asc())
            .get()
            .await?;

        Ok(identities
            .into_iter()
            .map(|identity| SenderOption {
                addresses: match identity.kind {
                    IdentityKind::Domain => identity
                        .senders
                        .iter()
                        .map(|sender| format!("{}@{}", sender.local_part, identity.name))
                        .collect(),
                    IdentityKind::Email => vec![identity.name.clone()],
                },
                verified: identity.status == IdentityStatus::Verified,
                kind: identity.kind,
                name: identity.name,
            })
            .collect())
    }

    /// SES identities are account-wide, so a name is taken per connection and region, whichever workspace added it.
    pub async fn taken(aws_connection_id: Uuid, region: &str, name: &str) -> laravel::Result<Option<Identity>> {
        Identity::first_where(
            Identity::aws_connection_id.eq(aws_connection_id) & Identity::region.eq(region) & Identity::name.eq(name),
        )
        .await
    }
}

#[derive(Serialize)]
pub struct SenderOption {
    pub kind: IdentityKind,
    pub name: String,
    pub addresses: Vec<String>,
    pub verified: bool,
}

pub fn domain_of(address: &str) -> &str {
    address.rsplit_once('@').map_or("", |(_, domain)| domain)
}
