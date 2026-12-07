mod fake;
pub mod iam;
pub mod limiter;

use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use laravel::config::app::Environment;
use laravel::container::Registrar;
use laravel::prelude::Enum;
use laravel::str::Uuid;
use serde::{Deserialize, Serialize};

use crate::config::{AwsDriver, Sesame};
use crate::models::Payload;
use crate::services::dns::{Dns, SystemDns};

pub use fake::{ACCOUNT_ID, FakeAws};

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Target {
    pub connection: Uuid,
    pub region: String,
}

#[async_trait]
pub trait AwsIdentity: Send + Sync {
    async fn caller_identity(&self, target: &Target) -> laravel::Result<CallerIdentity>;
    async fn workload_identity(&self) -> laravel::Result<Option<CallerIdentity>>;
}

#[async_trait]
pub trait SesGateway: Send + Sync {
    async fn account(&self, target: &Target) -> laravel::Result<SesAccount>;
    /// Succeeds when a review is already open: AWS answers a repeat request with a conflict.
    async fn request_production_access(
        &self,
        target: &Target,
        request: &ProductionAccessRequest,
    ) -> laravel::Result<()>;
    async fn enable_account_suppression(&self, target: &Target) -> laravel::Result<()>;
    /// Succeeds when the set already exists: names are deterministic, so an existing set is ours.
    async fn create_configuration_set(&self, target: &Target, name: &str) -> laravel::Result<()>;
    async fn put_event_destination(
        &self,
        target: &Target,
        configuration_set: &str,
        destination: &EventDestination,
    ) -> laravel::Result<()>;
    /// Returns the existing identity when the account already has one by that name: a domain verified by hand,
    /// or one created by an earlier try, is adopted rather than refused.
    async fn create_email_identity(
        &self,
        target: &Target,
        name: &str,
        configuration_set: Option<&str>,
    ) -> laravel::Result<EmailIdentity>;
    async fn email_identity(&self, target: &Target, name: &str) -> laravel::Result<Option<EmailIdentity>>;
    async fn put_mail_from(&self, target: &Target, identity: &str, mail_from_domain: &str) -> laravel::Result<()>;
    async fn put_identity_configuration_set(
        &self,
        target: &Target,
        identity: &str,
        configuration_set: &str,
    ) -> laravel::Result<()>;
    /// Succeeds when the identity is already gone.
    async fn delete_email_identity(&self, target: &Target, identity: &str) -> laravel::Result<()>;
    /// The account-level suppression list SES keeps for this region.
    async fn account_suppressions(&self, target: &Target) -> laravel::Result<Vec<AccountSuppression>>;
    /// Returns the tenant's ARN, creating it with its own suppression list when it doesn't exist yet.
    async fn create_tenant(&self, target: &Target, name: &str) -> laravel::Result<String>;
    /// Succeeds when the resource is already associated.
    async fn associate_with_tenant(
        &self,
        target: &Target,
        tenant: &str,
        resource: &TenantResource,
    ) -> laravel::Result<()>;
    /// Succeeds when the resource isn't associated.
    async fn dissociate_from_tenant(
        &self,
        target: &Target,
        tenant: &str,
        resource: &TenantResource,
    ) -> laravel::Result<()>;
    async fn put_tenant_reputation_policy(
        &self,
        target: &Target,
        tenant_arn: &str,
        policy: &str,
    ) -> laravel::Result<()>;
    async fn set_tenant_sending(
        &self,
        target: &Target,
        tenant_arn: &str,
        sending: TenantSending,
    ) -> laravel::Result<()>;
    async fn tenant_status(&self, target: &Target, tenant_arn: &str) -> laravel::Result<TenantStatus>;
    /// Must never retry: a retried send can deliver the same email twice...
    async fn send_email(&self, target: &Target, email: &OutgoingEmail) -> SendOutcome;
}

#[async_trait]
pub trait EventQueue: Send + Sync {
    async fn create_topic(&self, target: &Target, name: &str) -> laravel::Result<String>;
    async fn create_queue(&self, target: &Target, queue: &QueueSpec) -> laravel::Result<QueueRef>;
    async fn subscribe(&self, target: &Target, topic_arn: &str, queue_arn: &str) -> laravel::Result<String>;
    async fn receive(
        &self,
        target: &Target,
        queue_url: &str,
        max: u8,
        wait: Duration,
    ) -> laravel::Result<Vec<QueueMessage>>;
    async fn delete(&self, target: &Target, queue_url: &str, receipt_handles: &[String]) -> laravel::Result<()>;
    /// About how many messages wait in the queue.
    async fn depth(&self, target: &Target, queue_url: &str) -> laravel::Result<u64>;
    /// Moves a dead-letter queue's messages back to the queue they came from.
    async fn redrive(&self, target: &Target, dead_letter_arn: &str) -> laravel::Result<()>;
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct EventDestination {
    pub name: String,
    pub topic_arn: String,
    pub event_types: Vec<String>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct QueueSpec {
    pub name: String,
    pub dead_letter_arn: Option<String>,
    pub publisher_topic_arn: Option<String>,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct QueueRef {
    pub url: String,
    pub arn: String,
}

#[derive(Debug, thiserror::Error)]
#[error("access denied — add {action} to the IAM policy")]
pub struct AccessDenied {
    pub action: String,
}

/// Missing permissions won't fix themselves, so the step fails at once. A busy control plane does, so rather
/// than hold a worker the step is retried later; that counts against its tries, hence `THROTTLED_STEP_TRIES`.
pub fn step_error(error: laravel::Error) -> laravel::Error {
    if error.is::<AccessDenied>() {
        laravel::workflow::fatal(error)
    } else if error.is::<limiter::Throttled>() {
        laravel::workflow::retry_after(THROTTLE_RETRY, error)
    } else {
        error
    }
}

pub const THROTTLED_STEP_TRIES: u32 = 60;
const THROTTLE_RETRY: laravel::time::SignedDuration = laravel::time::SignedDuration::from_secs(5);

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct CallerIdentity {
    pub account_id: String,
    pub arn: String,
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct SesAccount {
    pub production_access: bool,
    pub sending_enabled: bool,
    pub enforcement_status: String,
    pub max_24h: f64,
    pub max_rate: f64,
    pub sent_24h: f64,
    pub review: Option<AccountReview>,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct AccountReview {
    pub case_id: String,
    pub status: ReviewStatus,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ReviewStatus {
    Pending,
    Granted,
    Denied,
    Failed,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct ProductionAccessRequest {
    pub mail_type: MailType,
    pub website_url: String,
    pub use_case: String,
    pub contacts: Vec<String>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MailType {
    Transactional,
    Marketing,
    Both,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct EmailIdentity {
    pub name: String,
    pub verified: bool,
    pub dkim_status: DkimStatus,
    pub dkim_tokens: Vec<String>,
    /// The zone DKIM CNAMEs point into. It differs between regions, so the driver supplies it.
    pub dkim_zone: String,
    pub configuration_set: Option<String>,
    pub mail_from_domain: Option<String>,
    pub mail_from_status: Option<MailFromStatus>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MailFromStatus {
    Pending,
    Success,
    Failed,
    TemporaryFailure,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum DkimStatus {
    Pending,
    Success,
    Failed,
    TemporaryFailure,
    NotStarted,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum TenantResource {
    ConfigurationSet(String),
    Identity(String),
}

impl TenantResource {
    pub fn name(&self) -> &str {
        match self {
            Self::ConfigurationSet(name) | Self::Identity(name) => name,
        }
    }
}

/// `Reinstated` resumes a tenant while findings are still open; `Enabled` lets the reputation policy pause it again.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum TenantSending {
    Enabled,
    Disabled,
    Reinstated,
}

/// What we set, and what AWS set: a tenant AWS disabled stays disabled whatever we do.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct TenantStatus {
    pub customer: TenantSending,
    pub aws: TenantSending,
}

impl TenantStatus {
    pub fn sending(&self) -> bool {
        self.customer != TenantSending::Disabled && self.aws != TenantSending::Disabled
    }
}

#[derive(Clone, Debug, Default)]
pub struct OutgoingEmail {
    pub from: String,
    pub to: Vec<String>,
    pub cc: Vec<String>,
    pub bcc: Vec<String>,
    pub reply_to: Vec<String>,
    pub subject: String,
    pub html: Option<String>,
    pub text: Option<String>,
    pub configuration_set: String,
    pub tenant: Option<String>,
    pub tags: Vec<(String, String)>,
    pub headers: Vec<(String, String)>,
}

impl From<Payload> for OutgoingEmail {
    fn from(payload: Payload) -> Self {
        Self {
            from: payload.from,
            to: payload.to,
            cc: payload.cc,
            bcc: payload.bcc,
            reply_to: payload.reply_to,
            subject: payload.subject,
            html: payload.html,
            text: payload.text,
            ..Self::default()
        }
    }
}

impl OutgoingEmail {
    pub fn recipients(&self) -> impl Iterator<Item = &String> {
        self.to.iter().chain(&self.cc).chain(&self.bcc)
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum SendOutcome {
    Accepted { message_id: String },
    AcceptedWithoutId,
    Throttled,
    Rejected { code: String, message: String },
    ServerError { message: String },
    TimedOut,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct AccountSuppression {
    pub email: String,
    pub reason: String,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct QueueMessage {
    pub message_id: String,
    pub receipt_handle: String,
    pub body: String,
}

pub fn register(app: &mut Registrar) {
    app.singleton(async |app| Ok(FakeAws::new(&app.config().section::<Sesame>().aws_region)));

    app.singleton_as(async |app| Ok(fake_driver(&app).await? as Arc<dyn SesGateway>));
    app.singleton_as(async |app| Ok(fake_driver(&app).await? as Arc<dyn EventQueue>));
    app.singleton_as(async |app| Ok(fake_driver(&app).await? as Arc<dyn AwsIdentity>));
    app.singleton_as(async |app| match app.config().section::<Sesame>().aws_driver {
        AwsDriver::Fake => Ok(fake_driver(&app).await? as Arc<dyn Dns>),
        AwsDriver::Real => Ok(Arc::new(SystemDns::new()?) as Arc<dyn Dns>),
    });
}

async fn fake_driver(app: &laravel::container::Container) -> laravel::Result<Arc<FakeAws>> {
    let config = app.config();
    let sesame = config.section::<Sesame>();

    match sesame.aws_driver {
        AwsDriver::Fake if fake_allowed(&config.app.env, sesame.allow_fake_aws) => app.resolve::<FakeAws>().await,
        AwsDriver::Fake => Err(laravel::Error::msg(
            "AWS_DRIVER=fake only runs in the local and testing environments; set ALLOW_FAKE_AWS=true to use it anyway",
        )),
        AwsDriver::Real => Err(laravel::Error::msg(
            "the real AWS driver isn't available yet; set AWS_DRIVER=fake",
        )),
    }
}

fn fake_allowed(env: &Environment, allowed: bool) -> bool {
    allowed || matches!(env, Environment::Local | Environment::Testing)
}
