use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::Identity;

#[model]
pub struct DnsRecord {
    pub id: Uuid,
    pub identity_id: Uuid,
    pub purpose: RecordPurpose,
    pub record_type: RecordType,
    pub host: String,
    pub value: String,
    pub priority: Option<i32>,
    pub status: RecordStatus,
    pub checked_at: Option<Timestamp>,

    #[belongs_to]
    pub identity: BelongsTo<Identity>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RecordPurpose {
    Dkim,
    MailFromMx,
    MailFromSpf,
    Dmarc,
    InboundMx,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "UPPERCASE")]
pub enum RecordType {
    Cname,
    Mx,
    Txt,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum RecordStatus {
    Pending,
    Verified,
    Failed,
}

#[derive(Clone, Debug)]
pub struct ExpectedRecord {
    pub purpose: RecordPurpose,
    pub record_type: RecordType,
    pub host: String,
    pub value: String,
    pub priority: Option<i32>,
}

impl ExpectedRecord {
    pub fn for_domain(domain: &str, region: &str, dkim_tokens: &[String], dkim_zone: &str) -> Vec<ExpectedRecord> {
        let mail_from = Identity::mail_from_for(domain);
        let dkim = dkim_tokens.iter().map(|token| ExpectedRecord {
            purpose: RecordPurpose::Dkim,
            record_type: RecordType::Cname,
            host: format!("{token}._domainkey.{domain}"),
            value: format!("{token}.{dkim_zone}"),
            priority: None,
        });

        dkim.chain([
            ExpectedRecord {
                purpose: RecordPurpose::MailFromMx,
                record_type: RecordType::Mx,
                host: mail_from.clone(),
                value: format!("feedback-smtp.{region}.amazonses.com"),
                priority: Some(10),
            },
            ExpectedRecord {
                purpose: RecordPurpose::MailFromSpf,
                record_type: RecordType::Txt,
                host: mail_from,
                value: "v=spf1 include:amazonses.com ~all".to_owned(),
                priority: None,
            },
            ExpectedRecord {
                purpose: RecordPurpose::Dmarc,
                record_type: RecordType::Txt,
                host: format!("_dmarc.{domain}"),
                value: format!("v=DMARC1; p=quarantine; rua=mailto:dmarc@{domain}"),
                priority: None,
            },
        ])
        .collect()
    }

    /// Hands the domain's mail to SES in its region.
    pub fn inbound_mx(domain: &str, region: &str) -> ExpectedRecord {
        ExpectedRecord {
            purpose: RecordPurpose::InboundMx,
            record_type: RecordType::Mx,
            host: domain.to_owned(),
            value: format!("inbound-smtp.{region}.amazonaws.com"),
            priority: Some(10),
        }
    }

    /// A receiving sub-domain proves it's yours with DKIM, and its MX hands mail to SES.
    pub fn for_receiving(domain: &str, region: &str, dkim_tokens: &[String], dkim_zone: &str) -> Vec<ExpectedRecord> {
        std::iter::once(Self::inbound_mx(domain, region))
            .chain(
                Self::for_domain(domain, region, dkim_tokens, dkim_zone)
                    .into_iter()
                    .filter(|record| record.purpose == RecordPurpose::Dkim),
            )
            .collect()
    }

    /// SPF and DMARC match on substance, not text: customers merge them with policies of their own.
    pub fn satisfied_by(&self, answers: &[String]) -> bool {
        let normalize = |value: &str| value.trim().trim_end_matches('.').to_ascii_lowercase();
        let expected = match self.priority {
            Some(priority) => format!("{priority} {}", normalize(&self.value)),
            None => normalize(&self.value),
        };

        answers
            .iter()
            .map(|answer| normalize(answer))
            .any(|answer| match self.purpose {
                RecordPurpose::Dkim | RecordPurpose::MailFromMx | RecordPurpose::InboundMx => answer == expected,
                RecordPurpose::MailFromSpf => answer.starts_with("v=spf1") && answer.contains("include:amazonses.com"),
                RecordPurpose::Dmarc => answer.starts_with("v=dmarc1"),
            })
    }
}

impl DnsRecord {
    pub fn expected(&self) -> ExpectedRecord {
        ExpectedRecord {
            purpose: self.purpose,
            record_type: self.record_type,
            host: self.host.clone(),
            value: self.value.clone(),
            priority: self.priority,
        }
    }
}
