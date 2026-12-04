use std::net::IpAddr;

use laravel::model::{BelongsTo, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::{AwsConnection, User};

#[model]
pub struct OperatorAcceptance {
    pub id: Uuid,
    pub user_id: Uuid,
    pub aws_connection_id: Uuid,
    pub statement_version: String,
    pub ip: Option<IpAddr>,
    pub accepted_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
    #[belongs_to]
    pub aws_connection: BelongsTo<AwsConnection>,
}

/// Bump the version whenever the wording changes, so every acceptance records the text it agreed to.
pub const OPERATOR_STATEMENT_VERSION: &str = "2026-12-04";

pub const OPERATOR_STATEMENT: [&str; 6] = [
    "You are responsible for how your tenants use this AWS account, and you must suspend any tenant that breaks the AWS Acceptable Use Policy.",
    "When AWS sends an abuse notice, you have two business days to remove the content or stop the sending it names.",
    "AWS is not the sender of these emails: you and your tenants are, including under laws such as CAN-SPAM.",
    "Tenants may only send from domains and addresses they control and have verified.",
    "Poor bounce or complaint rates from any tenant can get the whole account paused by AWS, so keep guardrails on and act on what they flag.",
    "Reselling AWS services may conflict with the AWS Customer Agreement. Get legal advice before charging for tenant sending.",
];
