use std::collections::HashMap;
use std::time::Duration;

use async_trait::async_trait;
use aws_config::sts::AssumeRoleProvider;
use aws_config::{BehaviorVersion, Region, SdkConfig};
use aws_credential_types::Credentials;
use aws_credential_types::provider::{ProvideCredentials, SharedCredentialsProvider};
use aws_sdk_sesv2::error::{DisplayErrorContext, ProvideErrorMetadata};
use aws_sdk_sesv2::types as ses;
use aws_sdk_sqs::types::{DeleteMessageBatchRequestEntry, QueueAttributeName};
use aws_smithy_http_client::tls::{Provider, rustls_provider::CryptoMode};
use laravel::str::Uuid;
use serde_json::json;
use tokio::sync::{Mutex, OnceCell};

use super::{
    AccessDenied, AccountReview, AccountSuppression, AwsIdentity, CallerIdentity, DkimStatus, EmailIdentity,
    EventDestination, EventQueue, ListedIdentity, MailFromStatus, MailReceiving, MailType, OutgoingEmail,
    ProductionAccessRequest, QueueMessage, QueueRef, QueueSpec, ReceiptRule, ReviewStatus, SendOutcome, SesAccount,
    SesGateway, Target, limiter,
};
use crate::models::{AwsConnection, CredentialMode};

/// Talks to AWS: each call runs with the target's connection credentials, or this server's own for workload
/// targets.
pub struct RealAws {
    workload: SdkConfig,
    workload_identity: OnceCell<Option<CallerIdentity>>,
    connections: Mutex<HashMap<(Uuid, i32), SharedCredentialsProvider>>,
}

impl RealAws {
    /// `profile` picks a named profile from `~/.aws`; otherwise the SDK's usual chain finds the credentials.
    pub async fn new(profile: Option<&str>) -> Self {
        let mut loader = aws_config::defaults(BehaviorVersion::latest()).http_client(
            aws_smithy_http_client::Builder::new()
                .tls_provider(Provider::Rustls(CryptoMode::Ring))
                .build_https(),
        );
        if let Some(profile) = profile {
            loader = loader.profile_name(profile);
        }

        Self {
            workload: loader.load().await,
            workload_identity: OnceCell::new(),
            connections: Mutex::default(),
        }
    }

    async fn config(&self, target: &Target) -> laravel::Result<SdkConfig> {
        let mut config = self.workload.to_builder().region(Region::new(target.region.clone()));
        if !target.connection.is_nil() {
            config = config.credentials_provider(self.credentials(target).await?);
        }

        Ok(config.build())
    }

    async fn credentials(&self, target: &Target) -> laravel::Result<SharedCredentialsProvider> {
        let connection = AwsConnection::find_or_fail(target.connection).await?;
        let key = (connection.id, connection.credential_version);
        let mut connections = self.connections.lock().await;
        if let Some(provider) = connections.get(&key) {
            return Ok(provider.clone());
        }

        let provider = match connection.credential_mode {
            CredentialMode::Workload => self.workload_credentials()?,
            CredentialMode::Static => {
                let (Some(key_id), Some(secret)) = (&connection.access_key_id, &connection.secret_access_key) else {
                    return Err(laravel::Error::msg("the connection has no access keys"));
                };
                SharedCredentialsProvider::new(Credentials::new(key_id, secret.as_str(), None, None, "sesame"))
            }
            CredentialMode::AssumeRole => {
                let (Some(role_arn), Some(external_id)) = (&connection.role_arn, &connection.external_id) else {
                    return Err(laravel::Error::msg("the connection has no role"));
                };
                let provider = AssumeRoleProvider::builder(role_arn)
                    .external_id(external_id.as_str())
                    .session_name("sesame")
                    .region(Region::new(target.region.clone()))
                    .configure(&self.workload)
                    .build()
                    .await;
                SharedCredentialsProvider::new(provider)
            }
        };
        connections.insert(key, provider.clone());

        Ok(provider)
    }

    fn workload_credentials(&self) -> laravel::Result<SharedCredentialsProvider> {
        self.workload
            .credentials_provider()
            .ok_or_else(|| laravel::Error::msg("this server has no AWS credentials of its own"))
    }

    async fn ses(&self, target: &Target) -> laravel::Result<aws_sdk_sesv2::Client> {
        limiter::control_plane(target).await?;

        Ok(aws_sdk_sesv2::Client::new(&self.config(target).await?))
    }

    async fn receipts(&self, target: &Target) -> laravel::Result<aws_sdk_ses::Client> {
        limiter::control_plane(target).await?;

        Ok(aws_sdk_ses::Client::new(&self.config(target).await?))
    }

    async fn s3(&self, target: &Target) -> laravel::Result<aws_sdk_s3::Client> {
        Ok(aws_sdk_s3::Client::new(&self.config(target).await?))
    }

    async fn sns(&self, target: &Target) -> laravel::Result<aws_sdk_sns::Client> {
        Ok(aws_sdk_sns::Client::new(&self.config(target).await?))
    }

    async fn sqs(&self, target: &Target) -> laravel::Result<aws_sdk_sqs::Client> {
        Ok(aws_sdk_sqs::Client::new(&self.config(target).await?))
    }
}

/// Missing permissions name the action to add; anything else keeps AWS's own explanation.
fn failure<E>(action: &str, error: E) -> laravel::Error
where
    E: ProvideErrorMetadata + std::error::Error + Send + Sync + 'static,
{
    match error.code() {
        Some("AccessDenied" | "AccessDeniedException" | "AuthorizationError" | "AuthorizationErrorException") => {
            AccessDenied {
                action: action.to_owned(),
            }
            .into()
        }
        _ => laravel::Error::msg(format!("{action}: {}", DisplayErrorContext(&error))),
    }
}

fn code_is<E: ProvideErrorMetadata>(error: &E, codes: &[&str]) -> bool {
    error.code().is_some_and(|code| codes.contains(&code))
}

#[async_trait]
impl AwsIdentity for RealAws {
    async fn caller_identity(&self, target: &Target) -> laravel::Result<CallerIdentity> {
        let sts = aws_sdk_sts::Client::new(&self.config(target).await?);
        let caller = sts
            .get_caller_identity()
            .send()
            .await
            .map_err(|error| failure("sts:GetCallerIdentity", error))?;

        Ok(CallerIdentity {
            account_id: caller.account.unwrap_or_default(),
            arn: caller.arn.unwrap_or_default(),
        })
    }

    async fn workload_identity(&self) -> laravel::Result<Option<CallerIdentity>> {
        let identity = self
            .workload_identity
            .get_or_try_init(async || {
                let Ok(provider) = self.workload_credentials() else {
                    return Ok(None);
                };
                if provider.provide_credentials().await.is_err() {
                    return Ok(None);
                }
                let region = self
                    .workload
                    .region()
                    .map_or_else(|| "us-east-1".to_owned(), ToString::to_string);

                self.caller_identity(&Target::workload(&region)).await.map(Some)
            })
            .await?;

        Ok(identity.clone())
    }
}

#[async_trait]
impl SesGateway for RealAws {
    async fn account(&self, target: &Target) -> laravel::Result<SesAccount> {
        let account = self
            .ses(target)
            .await?
            .get_account()
            .send()
            .await
            .map_err(|error| failure("ses:GetAccount", error))?;
        let quota = account.send_quota();
        let review = account
            .details()
            .and_then(ses::AccountDetails::review_details)
            .and_then(|review| {
                let status = match review.status()? {
                    ses::ReviewStatus::Pending => ReviewStatus::Pending,
                    ses::ReviewStatus::Granted => ReviewStatus::Granted,
                    ses::ReviewStatus::Denied => ReviewStatus::Denied,
                    _ => ReviewStatus::Failed,
                };
                Some(AccountReview {
                    case_id: review.case_id().unwrap_or_default().to_owned(),
                    status,
                })
            });

        Ok(SesAccount {
            production_access: account.production_access_enabled(),
            sending_enabled: account.sending_enabled(),
            enforcement_status: account.enforcement_status().unwrap_or_default().to_owned(),
            max_24h: quota.map_or(0.0, ses::SendQuota::max24_hour_send),
            max_rate: quota.map_or(0.0, ses::SendQuota::max_send_rate),
            sent_24h: quota.map_or(0.0, ses::SendQuota::sent_last24_hours),
            review,
        })
    }

    async fn request_production_access(
        &self,
        target: &Target,
        request: &ProductionAccessRequest,
    ) -> laravel::Result<()> {
        let mail_type = match request.mail_type {
            MailType::Marketing => ses::MailType::Marketing,
            MailType::Transactional | MailType::Both => ses::MailType::Transactional,
        };
        let result = self
            .ses(target)
            .await?
            .put_account_details()
            .mail_type(mail_type)
            .website_url(&request.website_url)
            .use_case_description(&request.use_case)
            .set_additional_contact_email_addresses(Some(request.contacts.clone()))
            .contact_language(ses::ContactLanguage::En)
            .production_access_enabled(true)
            .send()
            .await;

        match result {
            Err(error) if code_is(&error, &["ConflictException"]) => Ok(()),
            result => result
                .map(drop)
                .map_err(|error| failure("ses:PutAccountDetails", error)),
        }
    }

    /// An account that already chose its suppression reasons keeps them.
    async fn enable_account_suppression(&self, target: &Target) -> laravel::Result<()> {
        let client = self.ses(target).await?;
        let account = client
            .get_account()
            .send()
            .await
            .map_err(|error| failure("ses:GetAccount", error))?;
        if account
            .suppression_attributes()
            .is_some_and(|attributes| !attributes.suppressed_reasons().is_empty())
        {
            return Ok(());
        }

        client
            .put_account_suppression_attributes()
            .suppressed_reasons(ses::SuppressionListReason::Bounce)
            .suppressed_reasons(ses::SuppressionListReason::Complaint)
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("ses:PutAccountSuppressionAttributes", error))
    }

    async fn create_configuration_set(&self, target: &Target, name: &str) -> laravel::Result<()> {
        let result = self
            .ses(target)
            .await?
            .create_configuration_set()
            .configuration_set_name(name)
            .send()
            .await;

        match result {
            Err(error) if code_is(&error, &["AlreadyExistsException"]) => Ok(()),
            result => result
                .map(drop)
                .map_err(|error| failure("ses:CreateConfigurationSet", error)),
        }
    }

    async fn put_event_destination(
        &self,
        target: &Target,
        configuration_set: &str,
        destination: &EventDestination,
    ) -> laravel::Result<()> {
        let ses_client = self.ses(target).await?;
        let existing = ses_client
            .get_configuration_set_event_destinations()
            .configuration_set_name(configuration_set)
            .send()
            .await
            .map_err(|error| failure("ses:GetConfigurationSetEventDestinations", error))?;
        let event_types: Vec<ses::EventType> = destination
            .event_types
            .iter()
            .map(|event_type| ses::EventType::from(event_type.as_str()))
            .collect();
        let current = existing
            .event_destinations()
            .iter()
            .find(|existing| existing.name() == destination.name);

        if let Some(current) = current {
            let same_topic =
                current.sns_destination().map(ses::SnsDestination::topic_arn) == Some(destination.topic_arn.as_str());
            let mut types: Vec<&str> = current.matching_event_types().iter().map(|t| t.as_str()).collect();
            let mut wanted: Vec<&str> = event_types.iter().map(ses::EventType::as_str).collect();
            types.sort_unstable();
            wanted.sort_unstable();
            if current.enabled() && same_topic && types == wanted {
                return Ok(());
            }
        }

        let definition = ses::EventDestinationDefinition::builder()
            .enabled(true)
            .set_matching_event_types(Some(event_types))
            .sns_destination(
                ses::SnsDestination::builder()
                    .topic_arn(&destination.topic_arn)
                    .build()?,
            )
            .build();

        if current.is_some() {
            ses_client
                .update_configuration_set_event_destination()
                .configuration_set_name(configuration_set)
                .event_destination_name(&destination.name)
                .event_destination(definition)
                .send()
                .await
                .map(drop)
                .map_err(|error| failure("ses:UpdateConfigurationSetEventDestination", error))
        } else {
            ses_client
                .create_configuration_set_event_destination()
                .configuration_set_name(configuration_set)
                .event_destination_name(&destination.name)
                .event_destination(definition)
                .send()
                .await
                .map(drop)
                .map_err(|error| failure("ses:CreateConfigurationSetEventDestination", error))
        }
    }

    async fn create_email_identity(
        &self,
        target: &Target,
        name: &str,
        configuration_set: Option<&str>,
    ) -> laravel::Result<EmailIdentity> {
        let result = self
            .ses(target)
            .await?
            .create_email_identity()
            .email_identity(name)
            .set_configuration_set_name(configuration_set.map(str::to_owned))
            .send()
            .await;

        match result {
            Err(error) if code_is(&error, &["AlreadyExistsException"]) => {}
            result => drop(result.map_err(|error| failure("ses:CreateEmailIdentity", error))?),
        }

        self.email_identity(target, name)
            .await?
            .ok_or_else(|| laravel::Error::msg(format!("SES created {name} but can't find it")))
    }

    async fn email_identity(&self, target: &Target, name: &str) -> laravel::Result<Option<EmailIdentity>> {
        let result = self
            .ses(target)
            .await?
            .get_email_identity()
            .email_identity(name)
            .send()
            .await;
        let identity = match result {
            Err(error) if code_is(&error, &["NotFoundException"]) => return Ok(None),
            result => result.map_err(|error| failure("ses:GetEmailIdentity", error))?,
        };
        let dkim = identity.dkim_attributes();
        let mail_from = identity.mail_from_attributes();

        Ok(Some(EmailIdentity {
            name: name.to_lowercase(),
            verified: identity.verified_for_sending_status(),
            dkim_status: dkim
                .and_then(ses::DkimAttributes::status)
                .map_or(DkimStatus::NotStarted, dkim_status),
            dkim_tokens: dkim.map(|dkim| dkim.tokens().to_vec()).unwrap_or_default(),
            dkim_zone: dkim_zone(&target.region),
            configuration_set: identity.configuration_set_name().map(str::to_owned),
            mail_from_domain: mail_from.map(|from| from.mail_from_domain().to_owned()),
            mail_from_status: mail_from.map(|from| match from.mail_from_domain_status() {
                ses::MailFromDomainStatus::Success => MailFromStatus::Success,
                ses::MailFromDomainStatus::Failed => MailFromStatus::Failed,
                ses::MailFromDomainStatus::TemporaryFailure => MailFromStatus::TemporaryFailure,
                _ => MailFromStatus::Pending,
            }),
        }))
    }

    async fn email_identities(&self, target: &Target) -> laravel::Result<Vec<ListedIdentity>> {
        let client = self.ses(target).await?;
        let mut listed = Vec::new();
        let mut next_token = None;
        loop {
            let page = client
                .list_email_identities()
                .page_size(1000)
                .set_next_token(next_token)
                .send()
                .await
                .map_err(|error| failure("ses:ListEmailIdentities", error))?;
            listed.extend(page.email_identities().iter().filter_map(|identity| {
                Some(ListedIdentity {
                    name: identity.identity_name()?.to_lowercase(),
                    verified: identity.verification_status() == Some(&ses::VerificationStatus::Success),
                })
            }));
            next_token = page.next_token().map(str::to_owned);
            if next_token.is_none() {
                break;
            }
        }
        listed.sort_by(|a, b| a.name.cmp(&b.name));

        Ok(listed)
    }

    async fn put_mail_from(&self, target: &Target, identity: &str, mail_from_domain: &str) -> laravel::Result<()> {
        self.ses(target)
            .await?
            .put_email_identity_mail_from_attributes()
            .email_identity(identity)
            .mail_from_domain(mail_from_domain)
            .behavior_on_mx_failure(ses::BehaviorOnMxFailure::UseDefaultValue)
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("ses:PutEmailIdentityMailFromAttributes", error))
    }

    async fn put_identity_configuration_set(
        &self,
        target: &Target,
        identity: &str,
        configuration_set: &str,
    ) -> laravel::Result<()> {
        self.ses(target)
            .await?
            .put_email_identity_configuration_set_attributes()
            .email_identity(identity)
            .configuration_set_name(configuration_set)
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("ses:PutEmailIdentityConfigurationSetAttributes", error))
    }

    async fn delete_email_identity(&self, target: &Target, identity: &str) -> laravel::Result<()> {
        let result = self
            .ses(target)
            .await?
            .delete_email_identity()
            .email_identity(identity)
            .send()
            .await;

        match result {
            Err(error) if code_is(&error, &["NotFoundException"]) => Ok(()),
            result => result
                .map(drop)
                .map_err(|error| failure("ses:DeleteEmailIdentity", error)),
        }
    }

    async fn account_suppressions(&self, target: &Target) -> laravel::Result<Vec<AccountSuppression>> {
        let mut pages = self
            .ses(target)
            .await?
            .list_suppressed_destinations()
            .into_paginator()
            .send();
        let mut suppressions = Vec::new();
        while let Some(page) = pages.next().await {
            let page = page.map_err(|error| failure("ses:ListSuppressedDestinations", error))?;
            suppressions.extend(
                page.suppressed_destination_summaries()
                    .iter()
                    .map(|summary| AccountSuppression {
                        email: summary.email_address().to_owned(),
                        reason: summary.reason().as_str().to_owned(),
                    }),
            );
        }

        Ok(suppressions)
    }

    async fn send_email(&self, target: &Target, email: &OutgoingEmail) -> SendOutcome {
        match send(self, target, email).await {
            Ok(outcome) => outcome,
            Err(error) => SendOutcome::Rejected {
                code: "Invalid".to_owned(),
                message: error.to_string(),
            },
        }
    }
}

async fn send(aws: &RealAws, target: &Target, email: &OutgoingEmail) -> laravel::Result<SendOutcome> {
    let config = aws
        .config(target)
        .await?
        .to_builder()
        .retry_config(aws_config::retry::RetryConfig::disabled())
        .build();
    let content = |text: &str| ses::Content::builder().data(text).charset("UTF-8").build();
    let mut body = ses::Body::builder();
    if let Some(html) = &email.html {
        body = body.html(content(html)?);
    }
    if let Some(text) = &email.text {
        body = body.text(content(text)?);
    }
    let mut message = ses::Message::builder()
        .subject(content(&email.subject)?)
        .body(body.build());
    for (name, value) in &email.headers {
        message = message.headers(ses::MessageHeader::builder().name(name).value(value).build()?);
    }
    let tags = email
        .tags
        .iter()
        .map(|(name, value)| ses::MessageTag::builder().name(name).value(value).build())
        .collect::<Result<Vec<_>, _>>()?;
    let destination = ses::Destination::builder()
        .set_to_addresses(Some(email.to.clone()))
        .set_cc_addresses(Some(email.cc.clone()))
        .set_bcc_addresses(Some(email.bcc.clone()))
        .build();

    let result = aws_sdk_sesv2::Client::new(&config)
        .send_email()
        .from_email_address(&email.from)
        .destination(destination)
        .set_reply_to_addresses(Some(email.reply_to.clone()))
        .content(ses::EmailContent::builder().simple(message.build()).build())
        .configuration_set_name(&email.configuration_set)
        .set_email_tags(Some(tags))
        .send()
        .await;

    Ok(match result {
        Ok(sent) => match sent.message_id {
            Some(message_id) => SendOutcome::Accepted { message_id },
            None => SendOutcome::AcceptedWithoutId,
        },
        Err(error) => outcome_of(error),
    })
}

fn outcome_of(
    error: aws_sdk_sesv2::error::SdkError<
        aws_sdk_sesv2::operation::send_email::SendEmailError,
        aws_sdk_sesv2::config::http::HttpResponse,
    >,
) -> SendOutcome {
    use aws_sdk_sesv2::error::SdkError;

    let message = DisplayErrorContext(&error).to_string();
    match &error {
        // The request may have reached SES, so whether it sent is unknown.
        SdkError::TimeoutError(_) | SdkError::ResponseError(_) => SendOutcome::TimedOut,
        SdkError::DispatchFailure(failure) if failure.is_timeout() => SendOutcome::TimedOut,
        SdkError::DispatchFailure(_) => SendOutcome::ServerError { message },
        _ if code_is(
            &error,
            &["TooManyRequestsException", "Throttling", "ThrottlingException"],
        ) =>
        {
            SendOutcome::Throttled
        }
        SdkError::ServiceError(service) if service.raw().status().is_server_error() => {
            SendOutcome::ServerError { message }
        }
        _ => SendOutcome::Rejected {
            code: error.code().unwrap_or("Unknown").to_owned(),
            message,
        },
    }
}

fn dkim_status(status: &ses::DkimStatus) -> DkimStatus {
    match status {
        ses::DkimStatus::Success => DkimStatus::Success,
        ses::DkimStatus::Failed => DkimStatus::Failed,
        ses::DkimStatus::TemporaryFailure => DkimStatus::TemporaryFailure,
        ses::DkimStatus::NotStarted => DkimStatus::NotStarted,
        _ => DkimStatus::Pending,
    }
}

/// Regions launched after 2019 sign DKIM under their own zone.
fn dkim_zone(region: &str) -> String {
    const OWN_ZONE: [&str; 6] = [
        "af-south-1",
        "ap-northeast-3",
        "ap-southeast-3",
        "eu-south-1",
        "il-central-1",
        "me-south-1",
    ];

    if OWN_ZONE.contains(&region) {
        format!("dkim.{region}.amazonses.com")
    } else {
        "dkim.amazonses.com".to_owned()
    }
}

#[async_trait]
impl EventQueue for RealAws {
    async fn create_topic(&self, target: &Target, name: &str) -> laravel::Result<String> {
        let topic = self
            .sns(target)
            .await?
            .create_topic()
            .name(name)
            .send()
            .await
            .map_err(|error| failure("sns:CreateTopic", error))?;

        topic
            .topic_arn
            .ok_or_else(|| laravel::Error::msg("SNS created the topic without an ARN"))
    }

    async fn open_topic(&self, target: &Target, topic_arn: &str) -> laravel::Result<()> {
        let policy = json!({
            "Version": "2012-10-17",
            "Statement": [{
                "Sid": "AnyStackMayReport",
                "Effect": "Allow",
                "Principal": "*",
                "Action": "sns:Publish",
                "Resource": topic_arn,
            }],
        });

        self.sns(target)
            .await?
            .set_topic_attributes()
            .topic_arn(topic_arn)
            .attribute_name("Policy")
            .attribute_value(policy.to_string())
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("sns:SetTopicAttributes", error))
    }

    async fn create_queue(&self, target: &Target, queue: &QueueSpec) -> laravel::Result<QueueRef> {
        let sqs = self.sqs(target).await?;
        let mut attributes = HashMap::new();
        if let Some(topic_arn) = &queue.publisher_topic_arn {
            let policy = json!({
                "Version": "2012-10-17",
                "Statement": [{
                    "Effect": "Allow",
                    "Principal": { "Service": "sns.amazonaws.com" },
                    "Action": "sqs:SendMessage",
                    "Resource": "*",
                    "Condition": { "ArnEquals": { "aws:SourceArn": topic_arn } },
                }],
            });
            attributes.insert(QueueAttributeName::Policy, policy.to_string());
        }
        if let Some(dead_letter_arn) = &queue.dead_letter_arn {
            let redrive = json!({ "deadLetterTargetArn": dead_letter_arn, "maxReceiveCount": 5 });
            attributes.insert(QueueAttributeName::RedrivePolicy, redrive.to_string());
        }

        let created = sqs
            .create_queue()
            .queue_name(&queue.name)
            .set_attributes(Some(attributes.clone()))
            .send()
            .await;
        let url = match created {
            Ok(created) => created.queue_url.unwrap_or_default(),
            // An existing queue with other attributes: ours by name, so bring it up to date.
            Err(error) if code_is(&error, &["QueueAlreadyExists", "QueueNameExists"]) => {
                let url = sqs
                    .get_queue_url()
                    .queue_name(&queue.name)
                    .send()
                    .await
                    .map_err(|error| failure("sqs:GetQueueUrl", error))?
                    .queue_url
                    .unwrap_or_default();
                sqs.set_queue_attributes()
                    .queue_url(&url)
                    .set_attributes(Some(attributes))
                    .send()
                    .await
                    .map_err(|error| failure("sqs:SetQueueAttributes", error))?;
                url
            }
            Err(error) => return Err(failure("sqs:CreateQueue", error)),
        };
        let arn = sqs
            .get_queue_attributes()
            .queue_url(&url)
            .attribute_names(QueueAttributeName::QueueArn)
            .send()
            .await
            .map_err(|error| failure("sqs:GetQueueAttributes", error))?
            .attributes
            .and_then(|mut attributes| attributes.remove(&QueueAttributeName::QueueArn))
            .unwrap_or_default();

        Ok(QueueRef { url, arn })
    }

    async fn subscribe(&self, target: &Target, topic_arn: &str, queue_arn: &str) -> laravel::Result<String> {
        let subscription = self
            .sns(target)
            .await?
            .subscribe()
            .topic_arn(topic_arn)
            .protocol("sqs")
            .endpoint(queue_arn)
            .return_subscription_arn(true)
            .send()
            .await
            .map_err(|error| failure("sns:Subscribe", error))?;

        Ok(subscription.subscription_arn.unwrap_or_default())
    }

    async fn receive(
        &self,
        target: &Target,
        queue_url: &str,
        max: u8,
        wait: Duration,
    ) -> laravel::Result<Vec<QueueMessage>> {
        let received = self
            .sqs(target)
            .await?
            .receive_message()
            .queue_url(queue_url)
            .max_number_of_messages(i32::from(max.clamp(1, 10)))
            .wait_time_seconds(i32::try_from(wait.as_secs().min(20)).unwrap_or(20))
            .send()
            .await
            .map_err(|error| failure("sqs:ReceiveMessage", error))?;

        Ok(received
            .messages
            .unwrap_or_default()
            .into_iter()
            .map(|message| QueueMessage {
                message_id: message.message_id.unwrap_or_default(),
                receipt_handle: message.receipt_handle.unwrap_or_default(),
                body: message.body.unwrap_or_default(),
            })
            .collect())
    }

    async fn delete(&self, target: &Target, queue_url: &str, receipt_handles: &[String]) -> laravel::Result<()> {
        let sqs = self.sqs(target).await?;
        for batch in receipt_handles.chunks(10) {
            let entries = batch
                .iter()
                .enumerate()
                .map(|(index, handle)| {
                    DeleteMessageBatchRequestEntry::builder()
                        .id(index.to_string())
                        .receipt_handle(handle)
                        .build()
                })
                .collect::<Result<Vec<_>, _>>()?;
            sqs.delete_message_batch()
                .queue_url(queue_url)
                .set_entries(Some(entries))
                .send()
                .await
                .map_err(|error| failure("sqs:DeleteMessageBatch", error))?;
        }

        Ok(())
    }

    async fn depth(&self, target: &Target, queue_url: &str) -> laravel::Result<u64> {
        let attributes = self
            .sqs(target)
            .await?
            .get_queue_attributes()
            .queue_url(queue_url)
            .attribute_names(QueueAttributeName::ApproximateNumberOfMessages)
            .send()
            .await
            .map_err(|error| failure("sqs:GetQueueAttributes", error))?;

        Ok(attributes
            .attributes
            .and_then(|attributes| {
                attributes
                    .get(&QueueAttributeName::ApproximateNumberOfMessages)
                    .cloned()
            })
            .and_then(|count| count.parse().ok())
            .unwrap_or_default())
    }

    async fn redrive(&self, target: &Target, dead_letter_arn: &str) -> laravel::Result<()> {
        self.sqs(target)
            .await?
            .start_message_move_task()
            .source_arn(dead_letter_arn)
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("sqs:StartMessageMoveTask", error))
    }
}

#[async_trait]
impl MailReceiving for RealAws {
    async fn create_inbound_bucket(&self, target: &Target, bucket: &str, account_id: &str) -> laravel::Result<()> {
        use aws_sdk_s3::types::{BucketLocationConstraint, CreateBucketConfiguration, PublicAccessBlockConfiguration};

        let s3 = self.s3(target).await?;
        let mut create = s3.create_bucket().bucket(bucket);
        if target.region != "us-east-1" {
            let location = BucketLocationConstraint::from(target.region.as_str());
            create = create.create_bucket_configuration(
                CreateBucketConfiguration::builder()
                    .location_constraint(location)
                    .build(),
            );
        }
        match create.send().await {
            Err(error) if code_is(&error, &["BucketAlreadyOwnedByYou"]) => {}
            result => {
                result.map_err(|error| failure("s3:CreateBucket", error))?;
            }
        }

        s3.put_public_access_block()
            .bucket(bucket)
            .public_access_block_configuration(
                PublicAccessBlockConfiguration::builder()
                    .block_public_acls(true)
                    .ignore_public_acls(true)
                    .block_public_policy(true)
                    .restrict_public_buckets(true)
                    .build(),
            )
            .send()
            .await
            .map_err(|error| failure("s3:PutBucketPublicAccessBlock", error))?;

        let policy = json!({
            "Version": "2012-10-17",
            "Statement": [{
                "Sid": "SesMayStoreReceivedMail",
                "Effect": "Allow",
                "Principal": { "Service": "ses.amazonaws.com" },
                "Action": "s3:PutObject",
                "Resource": format!("arn:aws:s3:::{bucket}/*"),
                "Condition": { "StringEquals": { "aws:SourceAccount": account_id } },
            }],
        });
        s3.put_bucket_policy()
            .bucket(bucket)
            .policy(policy.to_string())
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("s3:PutBucketPolicy", error))
    }

    async fn allow_ses_publish(&self, target: &Target, topic_arn: &str, account_id: &str) -> laravel::Result<()> {
        let policy = json!({
            "Version": "2012-10-17",
            "Statement": [{
                "Sid": "SesMayNotify",
                "Effect": "Allow",
                "Principal": { "Service": "ses.amazonaws.com" },
                "Action": "sns:Publish",
                "Resource": topic_arn,
                "Condition": { "StringEquals": { "aws:SourceAccount": account_id } },
            }],
        });

        self.sns(target)
            .await?
            .set_topic_attributes()
            .topic_arn(topic_arn)
            .attribute_name("Policy")
            .attribute_value(policy.to_string())
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("sns:SetTopicAttributes", error))
    }

    async fn active_rule_set(&self, target: &Target) -> laravel::Result<Option<String>> {
        let active = self
            .receipts(target)
            .await?
            .describe_active_receipt_rule_set()
            .send()
            .await
            .map_err(|error| failure("ses:DescribeActiveReceiptRuleSet", error))?;

        Ok(active.metadata.and_then(|metadata| metadata.name))
    }

    async fn activate_rule_set(&self, target: &Target, name: &str) -> laravel::Result<()> {
        let ses = self.receipts(target).await?;
        match ses.create_receipt_rule_set().rule_set_name(name).send().await {
            Err(error) if code_is(&error, &["AlreadyExists"]) => {}
            result => {
                result.map_err(|error| failure("ses:CreateReceiptRuleSet", error))?;
            }
        }

        ses.set_active_receipt_rule_set()
            .rule_set_name(name)
            .send()
            .await
            .map(drop)
            .map_err(|error| failure("ses:SetActiveReceiptRuleSet", error))
    }

    async fn put_receipt_rule(&self, target: &Target, rule_set: &str, rule: &ReceiptRule) -> laravel::Result<()> {
        use aws_sdk_ses::types::{ReceiptAction, S3Action, TlsPolicy};

        let store = S3Action::builder()
            .bucket_name(&rule.bucket)
            .object_key_prefix(&rule.prefix)
            .topic_arn(&rule.topic_arn)
            .build()
            .map_err(|error| laravel::Error::msg(error.to_string()))?;
        let receipt_rule = aws_sdk_ses::types::ReceiptRule::builder()
            .name(&rule.name)
            .enabled(true)
            .scan_enabled(true)
            .tls_policy(TlsPolicy::Require)
            .set_recipients(Some(rule.recipients.clone()))
            .actions(ReceiptAction::builder().s3_action(store).build())
            .build()
            .map_err(|error| laravel::Error::msg(error.to_string()))?;

        let ses = self.receipts(target).await?;
        let created = ses
            .create_receipt_rule()
            .rule_set_name(rule_set)
            .rule(receipt_rule.clone())
            .send()
            .await;
        match created {
            Err(error) if code_is(&error, &["AlreadyExists"]) => ses
                .update_receipt_rule()
                .rule_set_name(rule_set)
                .rule(receipt_rule)
                .send()
                .await
                .map(drop)
                .map_err(|error| failure("ses:UpdateReceiptRule", error)),
            result => result
                .map(drop)
                .map_err(|error| failure("ses:CreateReceiptRule", error)),
        }
    }

    async fn delete_receipt_rule(&self, target: &Target, rule_set: &str, name: &str) -> laravel::Result<()> {
        let result = self
            .receipts(target)
            .await?
            .delete_receipt_rule()
            .rule_set_name(rule_set)
            .rule_name(name)
            .send()
            .await;

        match result {
            Err(error) if code_is(&error, &["RuleSetDoesNotExist", "RuleDoesNotExist"]) => Ok(()),
            result => result
                .map(drop)
                .map_err(|error| failure("ses:DeleteReceiptRule", error)),
        }
    }

    async fn inbound_object(&self, target: &Target, bucket: &str, key: &str) -> laravel::Result<Vec<u8>> {
        let object = self
            .s3(target)
            .await?
            .get_object()
            .bucket(bucket)
            .key(key)
            .send()
            .await
            .map_err(|error| failure("s3:GetObject", error))?;

        let body = object
            .body
            .collect()
            .await
            .map_err(|error| laravel::Error::msg(error.to_string()))?;

        Ok(body.into_bytes().to_vec())
    }
}
