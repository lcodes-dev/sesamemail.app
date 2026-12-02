mod fake;
pub mod limiter;

use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use laravel::config::app::Environment;
use laravel::container::Registrar;
use laravel::str::Uuid;
use serde::{Deserialize, Serialize};

use crate::config::{AwsDriver, Sesame};

pub use fake::{Call, FakeAws};

/// The account and region an AWS call goes to, through the credentials of one connection.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Target {
    pub connection: Uuid,
    pub region: String,
}

#[async_trait]
pub trait AwsIdentity: Send + Sync {
    async fn caller_identity(&self, target: &Target) -> laravel::Result<CallerIdentity>;
}

#[async_trait]
pub trait SesGateway: Send + Sync {
    async fn account(&self, target: &Target) -> laravel::Result<SesAccount>;
    async fn create_email_identity(
        &self,
        target: &Target,
        name: &str,
        configuration_set: Option<&str>,
    ) -> laravel::Result<EmailIdentity>;
    async fn email_identity(&self, target: &Target, name: &str) -> laravel::Result<Option<EmailIdentity>>;
    /// Sends once. Implementations never retry, so every outcome maps to exactly one SES call.
    async fn send_email(&self, target: &Target, email: &OutgoingEmail) -> SendOutcome;
}

#[async_trait]
pub trait EventQueue: Send + Sync {
    async fn receive(
        &self,
        target: &Target,
        queue_url: &str,
        max: u8,
        wait: Duration,
    ) -> laravel::Result<Vec<QueueMessage>>;
    async fn delete(&self, target: &Target, queue_url: &str, receipt_handles: &[String]) -> laravel::Result<()>;
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct CallerIdentity {
    pub account_id: String,
    pub arn: String,
}

#[derive(Clone, Debug, PartialEq)]
pub struct SesAccount {
    pub production_access: bool,
    pub sending_enabled: bool,
    pub enforcement_status: String,
    pub max_24h: f64,
    pub max_rate: f64,
    pub sent_24h: f64,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct EmailIdentity {
    pub name: String,
    pub verified: bool,
    pub dkim_status: DkimStatus,
    pub dkim_tokens: Vec<String>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum DkimStatus {
    Pending,
    Success,
    Failed,
    TemporaryFailure,
    NotStarted,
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
}

impl OutgoingEmail {
    pub fn recipients(&self) -> impl Iterator<Item = &String> {
        self.to.iter().chain(&self.cc).chain(&self.bcc)
    }
}

/// How SES answered one `SendEmail`, in the shapes the send job tells apart.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum SendOutcome {
    Accepted { message_id: String },
    AcceptedWithoutId,
    Throttled,
    Rejected { code: String, message: String },
    ServerError { message: String },
    TimedOut,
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
