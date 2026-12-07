use std::collections::{HashMap, HashSet, VecDeque};
use std::sync::Mutex;
use std::time::Duration;

use async_trait::async_trait;
use laravel::str;
use laravel::time::{SignedDuration, Timestamp};
use serde_json::json;
use sha2::{Digest, Sha256};

use super::limiter;
use super::{
    AccessDenied, AccountReview, AccountSuppression, AwsIdentity, CallerIdentity, DkimStatus, EmailIdentity,
    EventDestination, EventQueue, MailFromStatus, OutgoingEmail, ProductionAccessRequest, QueueMessage, QueueRef,
    QueueSpec, ReviewStatus, SendOutcome, SesAccount, SesGateway, Target, TenantResource, TenantSending, TenantStatus,
};
use crate::models::{ExpectedRecord, Identity, RecordType};
use crate::services::dns::Dns;

pub const ACCOUNT_ID: &str = "123456789012";
const VERIFICATION_DELAY: SignedDuration = SignedDuration::from_secs(20);
const REVIEW_DELAY: SignedDuration = SignedDuration::from_secs(60);
const DKIM_ZONE: &str = "dkim.amazonses.com";
const VISIBILITY_TIMEOUT: SignedDuration = SignedDuration::from_secs(60);

pub struct FakeAws {
    production_region: String,
    state: Mutex<State>,
}

#[derive(Default)]
struct State {
    calls: Vec<&'static str>,
    denied: HashSet<&'static str>,
    without_workload: bool,
    identities: HashMap<(String, String), FakeIdentity>,
    configuration_sets: HashMap<(String, String), HashMap<String, EventDestination>>,
    queues: HashMap<String, VecDeque<QueueMessage>>,
    in_flight: HashMap<String, (String, QueueMessage, Timestamp)>,
    reviews: HashMap<String, FakeReview>,
    account_suppressions: HashMap<String, Vec<AccountSuppression>>,
    tenants: HashMap<String, FakeTenant>,
    sent: Vec<OutgoingEmail>,
}

impl State {
    fn identity_mut(&mut self, target: &Target, name: &str) -> laravel::Result<&mut FakeIdentity> {
        self.identities
            .get_mut(&(target.region.clone(), name.to_lowercase()))
            .ok_or_else(|| laravel::Error::msg(format!("NotFoundException: {name}")))
    }

    fn redeliver_expired(&mut self, now: Timestamp) {
        let expired: Vec<String> = self
            .in_flight
            .iter()
            .filter(|(_, (_, _, received))| now.duration_since(*received) >= VISIBILITY_TIMEOUT)
            .map(|(handle, _)| handle.clone())
            .collect();

        for handle in expired {
            if let Some((region, message, _)) = self.in_flight.remove(&handle) {
                self.queues.entry(region).or_default().push_back(message);
            }
        }
    }
}

impl State {
    fn tenant_mut(&mut self, arn: &str) -> laravel::Result<&mut FakeTenant> {
        self.tenants
            .get_mut(arn)
            .ok_or_else(|| laravel::Error::msg(format!("NotFoundException: tenant {arn}")))
    }

    fn tenant_named(&self, region: &str, name: &str) -> Option<&FakeTenant> {
        self.tenants.get(&tenant_arn(region, name))
    }

    /// Mirrors SES: a tenant send needs the tenant enabled and its configuration set and identity associated.
    fn tenant_refusal(&self, target: &Target, email: &OutgoingEmail) -> Option<SendOutcome> {
        let name = email.tenant.as_deref()?;
        let rejected = |message: String| {
            Some(SendOutcome::Rejected {
                code: "BadRequestException".to_owned(),
                message,
            })
        };
        let Some(tenant) = self.tenant_named(&target.region, name) else {
            return rejected(format!("Tenant {name} does not exist."));
        };
        if !tenant.status().sending() {
            return Some(SendOutcome::Rejected {
                code: "SendingPausedException".to_owned(),
                message: format!("Sending is paused for tenant {name}."),
            });
        }

        let from = email
            .from
            .rsplit_once('<')
            .map_or(email.from.as_str(), |(_, rest)| rest.trim_end_matches('>'));
        let identity_associated = [from, crate::models::domain_of(from)].iter().any(|identity| {
            tenant
                .associations
                .contains(&TenantResource::Identity((*identity).to_lowercase()))
        });
        let set_associated = tenant
            .associations
            .contains(&TenantResource::ConfigurationSet(email.configuration_set.clone()));
        if !identity_associated || !set_associated {
            return rejected(format!(
                "The identity or configuration set isn't associated with tenant {name}."
            ));
        }

        None
    }
}

struct FakeTenant {
    associations: Vec<TenantResource>,
    reputation_policy: String,
    customer: TenantSending,
    aws: TenantSending,
}

impl FakeTenant {
    fn status(&self) -> TenantStatus {
        TenantStatus {
            customer: self.customer,
            aws: self.aws,
        }
    }
}

struct FakeIdentity {
    created: Timestamp,
    configuration_set: Option<String>,
    mail_from_domain: Option<String>,
}

impl FakeIdentity {
    /// Stands in for the customer publishing the records and SES seeing them.
    fn published(&self, name: &str) -> bool {
        !name.contains("fail") && laravel::now().timestamp().duration_since(self.created) >= VERIFICATION_DELAY
    }
}

struct FakeReview {
    requested: Timestamp,
    denied: bool,
}

impl FakeReview {
    /// Stands in for AWS support reading the request; a website containing `fail` is turned down.
    fn status(&self) -> ReviewStatus {
        match laravel::now().timestamp().duration_since(self.requested) >= REVIEW_DELAY {
            false => ReviewStatus::Pending,
            true if self.denied => ReviewStatus::Denied,
            true => ReviewStatus::Granted,
        }
    }
}

impl FakeAws {
    pub fn new(production_region: &str) -> Self {
        Self {
            production_region: production_region.to_owned(),
            state: Mutex::default(),
        }
    }

    pub fn calls_to(&self, operation: &str) -> usize {
        self.state().calls.iter().filter(|call| **call == operation).count()
    }

    pub fn event_destination(&self, region: &str, configuration_set: &str, name: &str) -> Option<EventDestination> {
        self.state()
            .configuration_sets
            .get(&(region.to_owned(), configuration_set.to_owned()))?
            .get(name)
            .cloned()
    }

    pub fn tenant_associations(&self, region: &str, tenant: &str) -> Vec<TenantResource> {
        self.state()
            .tenant_named(region, tenant)
            .map(|tenant| tenant.associations.clone())
            .unwrap_or_default()
    }

    pub fn tenant_reputation_policy(&self, region: &str, tenant: &str) -> Option<String> {
        Some(self.state().tenant_named(region, tenant)?.reputation_policy.clone())
    }

    pub fn tenant_status(&self, region: &str, tenant: &str) -> Option<TenantStatus> {
        Some(self.state().tenant_named(region, tenant)?.status())
    }

    /// Stands in for AWS pausing a tenant on its own, which only AWS can undo.
    pub fn disable_tenant_by_aws(&self, region: &str, tenant: &str) {
        if let Some(tenant) = self.state().tenants.get_mut(&tenant_arn(region, tenant)) {
            tenant.aws = TenantSending::Disabled;
        }
    }

    /// Every email SES accepted, in order.
    pub fn sent(&self) -> Vec<OutgoingEmail> {
        self.state().sent.clone()
    }

    pub fn deny(&self, operation: &'static str) {
        self.state().denied.insert(operation);
    }

    pub fn without_workload_credentials(&self) {
        self.state().without_workload = true;
    }

    fn state(&self) -> std::sync::MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(|poisoned| poisoned.into_inner())
    }

    fn record(&self, operation: &'static str) -> std::sync::MutexGuard<'_, State> {
        let mut state = self.state();
        state.calls.push(operation);
        state
    }

    async fn call(
        &self,
        operation: &'static str,
        target: &Target,
    ) -> laravel::Result<std::sync::MutexGuard<'_, State>> {
        if operation.starts_with("ses:") && operation != "ses:SendEmail" {
            limiter::control_plane(target).await?;
        }
        let state = self.record(operation);

        if state.denied.contains(operation) {
            return Err(AccessDenied {
                action: operation.to_owned(),
            }
            .into());
        }
        Ok(state)
    }

    fn identity(&self, state: &State, target: &Target, name: &str) -> Option<EmailIdentity> {
        let identity = state.identities.get(&(target.region.clone(), name.to_owned()))?;
        let verified = identity.published(name);
        let (dkim_status, mail_from_status) = match (verified, name.contains("fail")) {
            (true, _) => (DkimStatus::Success, MailFromStatus::Success),
            (false, true) => (DkimStatus::Failed, MailFromStatus::Failed),
            (false, false) => (DkimStatus::Pending, MailFromStatus::Pending),
        };

        Some(EmailIdentity {
            name: name.to_owned(),
            verified,
            dkim_status,
            dkim_tokens: if name.contains('@') {
                Vec::new()
            } else {
                dkim_tokens(name)
            },
            dkim_zone: DKIM_ZONE.to_owned(),
            configuration_set: identity.configuration_set.clone(),
            mail_from_domain: identity.mail_from_domain.clone(),
            mail_from_status: identity.mail_from_domain.as_ref().map(|_| mail_from_status),
        })
    }
}

#[async_trait]
impl AwsIdentity for FakeAws {
    async fn caller_identity(&self, target: &Target) -> laravel::Result<CallerIdentity> {
        drop(self.call("sts:GetCallerIdentity", target).await?);

        Ok(caller())
    }

    async fn workload_identity(&self) -> laravel::Result<Option<CallerIdentity>> {
        Ok((!self.state().without_workload).then(caller))
    }
}

#[async_trait]
impl SesGateway for FakeAws {
    async fn account(&self, target: &Target) -> laravel::Result<SesAccount> {
        let state = self.call("ses:GetAccount", target).await?;
        let review = state.reviews.get(&target.region).map(|review| AccountReview {
            case_id: case_id(&target.region),
            status: review.status(),
        });
        let production = target.region == self.production_region
            || review
                .as_ref()
                .is_some_and(|review| review.status == ReviewStatus::Granted);

        Ok(SesAccount {
            production_access: production,
            sending_enabled: true,
            enforcement_status: "HEALTHY".to_owned(),
            max_24h: if production { 50_000.0 } else { 200.0 },
            max_rate: if production { 14.0 } else { 1.0 },
            sent_24h: 0.0,
            review,
        })
    }

    async fn request_production_access(
        &self,
        target: &Target,
        request: &ProductionAccessRequest,
    ) -> laravel::Result<()> {
        let mut state = self.call("ses:PutAccountDetails", target).await?;
        if state
            .reviews
            .get(&target.region)
            .is_some_and(|review| review.status() == ReviewStatus::Pending)
        {
            return Ok(());
        }
        state.reviews.insert(
            target.region.clone(),
            FakeReview {
                requested: laravel::now().timestamp(),
                denied: request.website_url.contains("fail"),
            },
        );

        Ok(())
    }

    async fn enable_account_suppression(&self, target: &Target) -> laravel::Result<()> {
        drop(self.call("ses:PutAccountSuppressionAttributes", target).await?);

        Ok(())
    }

    async fn create_configuration_set(&self, target: &Target, name: &str) -> laravel::Result<()> {
        let mut state = self.call("ses:CreateConfigurationSet", target).await?;
        state
            .configuration_sets
            .entry((target.region.clone(), name.to_owned()))
            .or_default();

        Ok(())
    }

    async fn put_event_destination(
        &self,
        target: &Target,
        configuration_set: &str,
        destination: &EventDestination,
    ) -> laravel::Result<()> {
        let operation = {
            let state = self.call("ses:GetConfigurationSetEventDestinations", target).await?;
            let Some(destinations) = state
                .configuration_sets
                .get(&(target.region.clone(), configuration_set.to_owned()))
            else {
                return Err(laravel::Error::msg(format!(
                    "NotFoundException: configuration set {configuration_set} does not exist"
                )));
            };

            match destinations.get(&destination.name) {
                Some(existing) if existing == destination => return Ok(()),
                Some(_) => "ses:UpdateConfigurationSetEventDestination",
                None => "ses:CreateConfigurationSetEventDestination",
            }
        };

        let mut state = self.call(operation, target).await?;
        state
            .configuration_sets
            .entry((target.region.clone(), configuration_set.to_owned()))
            .or_default()
            .insert(destination.name.clone(), destination.clone());

        Ok(())
    }

    async fn create_email_identity(
        &self,
        target: &Target,
        name: &str,
        configuration_set: Option<&str>,
    ) -> laravel::Result<EmailIdentity> {
        let mut state = self.call("ses:CreateEmailIdentity", target).await?;
        let name = name.to_lowercase();

        state
            .identities
            .entry((target.region.clone(), name.clone()))
            .or_insert_with(|| FakeIdentity {
                created: laravel::now().timestamp(),
                configuration_set: configuration_set.map(str::to_owned),
                mail_from_domain: None,
            });

        Ok(self.identity(&state, target, &name).expect("just stored"))
    }

    async fn email_identity(&self, target: &Target, name: &str) -> laravel::Result<Option<EmailIdentity>> {
        let state = self.call("ses:GetEmailIdentity", target).await?;

        Ok(self.identity(&state, target, &name.to_lowercase()))
    }

    async fn put_mail_from(&self, target: &Target, identity: &str, mail_from_domain: &str) -> laravel::Result<()> {
        let mut state = self.call("ses:PutEmailIdentityMailFromAttributes", target).await?;
        state.identity_mut(target, identity)?.mail_from_domain = Some(mail_from_domain.to_owned());

        Ok(())
    }

    async fn put_identity_configuration_set(
        &self,
        target: &Target,
        identity: &str,
        configuration_set: &str,
    ) -> laravel::Result<()> {
        let mut state = self
            .call("ses:PutEmailIdentityConfigurationSetAttributes", target)
            .await?;
        state.identity_mut(target, identity)?.configuration_set = Some(configuration_set.to_owned());

        Ok(())
    }

    async fn delete_email_identity(&self, target: &Target, identity: &str) -> laravel::Result<()> {
        let mut state = self.call("ses:DeleteEmailIdentity", target).await?;
        let resource = TenantResource::Identity(identity.to_lowercase());
        let region_tenants = format!("arn:aws:ses:{}:", target.region);
        if state
            .tenants
            .iter()
            .any(|(arn, tenant)| arn.starts_with(&region_tenants) && tenant.associations.contains(&resource))
        {
            return Err(laravel::Error::msg(format!(
                "ConflictException: {identity} is still associated with a tenant"
            )));
        }
        state
            .identities
            .remove(&(target.region.clone(), identity.to_lowercase()));

        Ok(())
    }

    async fn account_suppressions(&self, target: &Target) -> laravel::Result<Vec<AccountSuppression>> {
        let state = self.call("ses:ListSuppressedDestinations", target).await?;

        Ok(state
            .account_suppressions
            .get(&target.region)
            .cloned()
            .unwrap_or_default())
    }

    async fn create_tenant(&self, target: &Target, name: &str) -> laravel::Result<String> {
        let mut state = self.call("ses:CreateTenant", target).await?;
        let arn = tenant_arn(&target.region, name);
        state.tenants.entry(arn.clone()).or_insert_with(|| FakeTenant {
            associations: Vec::new(),
            reputation_policy: "standard".to_owned(),
            customer: TenantSending::Enabled,
            aws: TenantSending::Enabled,
        });

        Ok(arn)
    }

    async fn associate_with_tenant(
        &self,
        target: &Target,
        tenant: &str,
        resource: &TenantResource,
    ) -> laravel::Result<()> {
        let mut state = self.call("ses:CreateTenantResourceAssociation", target).await?;
        let tenant = state.tenant_mut(&tenant_arn(&target.region, tenant))?;
        if !tenant.associations.contains(resource) {
            tenant.associations.push(resource.clone());
        }

        Ok(())
    }

    async fn dissociate_from_tenant(
        &self,
        target: &Target,
        tenant: &str,
        resource: &TenantResource,
    ) -> laravel::Result<()> {
        let mut state = self.call("ses:DeleteTenantResourceAssociation", target).await?;
        state
            .tenant_mut(&tenant_arn(&target.region, tenant))?
            .associations
            .retain(|associated| associated != resource);

        Ok(())
    }

    async fn put_tenant_reputation_policy(
        &self,
        target: &Target,
        tenant_arn: &str,
        policy: &str,
    ) -> laravel::Result<()> {
        let mut state = self.call("ses:UpdateReputationEntityPolicy", target).await?;
        state.tenant_mut(tenant_arn)?.reputation_policy = policy.to_owned();

        Ok(())
    }

    async fn set_tenant_sending(
        &self,
        target: &Target,
        tenant_arn: &str,
        sending: TenantSending,
    ) -> laravel::Result<()> {
        let mut state = self
            .call("ses:UpdateReputationEntityCustomerManagedStatus", target)
            .await?;
        state.tenant_mut(tenant_arn)?.customer = sending;

        Ok(())
    }

    async fn tenant_status(&self, target: &Target, tenant_arn: &str) -> laravel::Result<TenantStatus> {
        let mut state = self.call("ses:GetReputationEntity", target).await?;

        Ok(state.tenant_mut(tenant_arn)?.status())
    }

    async fn send_email(&self, target: &Target, email: &OutgoingEmail) -> SendOutcome {
        let mut state = match self.call("ses:SendEmail", target).await {
            Ok(state) => state,
            Err(error) => {
                return SendOutcome::Rejected {
                    code: "AccessDeniedException".to_owned(),
                    message: error.to_string(),
                };
            }
        };
        if let Some(refusal) = state.tenant_refusal(target, email) {
            return refusal;
        }
        let first = email.to.first().map(String::as_str).unwrap_or_default();

        if first.contains("+timeout") {
            return SendOutcome::TimedOut;
        }
        if first.contains("+throttle") {
            return SendOutcome::Throttled;
        }
        if first.contains("+error") {
            return SendOutcome::ServerError {
                message: "Service unavailable".to_owned(),
            };
        }
        if first.contains("+noid") {
            return SendOutcome::AcceptedWithoutId;
        }
        if first.contains("+reject") {
            return SendOutcome::Rejected {
                code: "MessageRejected".to_owned(),
                message: "Email address is not verified.".to_owned(),
            };
        }

        let message_id = format!("fake-{}", str::uuid7());
        let queue = state.queues.entry(target.region.clone()).or_default();

        queue.push_back(sns_notification(target, email, &message_id, "Send", json!({})));
        for recipient in email.recipients() {
            let (event_type, detail) = outcome_for(recipient);
            queue.push_back(sns_notification(target, email, &message_id, event_type, detail));
        }
        let suppressed = email.recipients().filter_map(|recipient| {
            let reason = match outcome_for(recipient).0 {
                "Bounce" => "BOUNCE",
                "Complaint" => "COMPLAINT",
                _ => return None,
            };
            Some(AccountSuppression {
                email: recipient.clone(),
                reason: reason.to_owned(),
            })
        });
        // Tenants keep their own suppression list, so their bounces stay off the account-level one.
        if email.tenant.is_none() {
            state
                .account_suppressions
                .entry(target.region.clone())
                .or_default()
                .extend(suppressed);
        }

        state.sent.push(email.clone());

        SendOutcome::Accepted { message_id }
    }
}

#[async_trait]
impl EventQueue for FakeAws {
    async fn create_topic(&self, target: &Target, name: &str) -> laravel::Result<String> {
        drop(self.call("sns:CreateTopic", target).await?);

        Ok(format!("arn:aws:sns:{}:{ACCOUNT_ID}:{name}", target.region))
    }

    async fn create_queue(&self, target: &Target, queue: &QueueSpec) -> laravel::Result<QueueRef> {
        drop(self.call("sqs:CreateQueue", target).await?);

        Ok(QueueRef {
            url: format!(
                "https://sqs.{}.amazonaws.com/{ACCOUNT_ID}/{}",
                target.region, queue.name
            ),
            arn: format!("arn:aws:sqs:{}:{ACCOUNT_ID}:{}", target.region, queue.name),
        })
    }

    async fn subscribe(&self, target: &Target, topic_arn: &str, _queue_arn: &str) -> laravel::Result<String> {
        drop(self.call("sns:Subscribe", target).await?);

        Ok(format!("{topic_arn}:{}", str::uuid7()))
    }

    async fn receive(
        &self,
        target: &Target,
        _queue_url: &str,
        max: u8,
        _wait: Duration,
    ) -> laravel::Result<Vec<QueueMessage>> {
        let mut state = self.call("sqs:ReceiveMessage", target).await?;
        let now = laravel::now().timestamp();
        state.redeliver_expired(now);

        let queue = state.queues.entry(target.region.clone()).or_default();
        let mut messages: Vec<QueueMessage> = (0..max).map_while(|_| queue.pop_front()).collect();

        for message in &mut messages {
            message.receipt_handle = str::random(32);
            let entry = (target.region.clone(), message.clone(), now);
            state.in_flight.insert(message.receipt_handle.clone(), entry);
        }

        Ok(messages)
    }

    async fn depth(&self, target: &Target, queue_url: &str) -> laravel::Result<u64> {
        let state = self.call("sqs:GetQueueAttributes", target).await?;
        let waiting = state.queues.get(&target.region).map_or(0, VecDeque::len);

        Ok(if queue_url.ends_with("-dlq") { 0 } else { waiting as u64 })
    }

    async fn redrive(&self, target: &Target, _dead_letter_arn: &str) -> laravel::Result<()> {
        self.call("sqs:StartMessageMoveTask", target).await.map(drop)
    }

    async fn delete(&self, target: &Target, _queue_url: &str, receipt_handles: &[String]) -> laravel::Result<()> {
        let mut state = self.call("sqs:DeleteMessageBatch", target).await?;

        for handle in receipt_handles {
            state.in_flight.remove(handle);
        }

        Ok(())
    }
}

fn case_id(region: &str) -> String {
    hex::encode(&Sha256::digest(format!("case:{region}").as_bytes())[..5])
}

fn tenant_arn(region: &str, name: &str) -> String {
    format!("arn:aws:ses:{region}:{ACCOUNT_ID}:tenant/{name}")
}

fn caller() -> CallerIdentity {
    CallerIdentity {
        account_id: ACCOUNT_ID.to_owned(),
        arn: format!("arn:aws:iam::{ACCOUNT_ID}:role/sesame"),
    }
}

fn dkim_tokens(name: &str) -> Vec<String> {
    (0..3)
        .map(|index| hex::encode(&Sha256::digest(format!("{name}:{index}").as_bytes())[..16]))
        .collect()
}

fn outcome_for(recipient: &str) -> (&'static str, serde_json::Value) {
    let timestamp = laravel::now().timestamp().to_string();

    if recipient.contains("bounce") || recipient.starts_with("suppressionlist@") {
        let sub_type = if recipient.starts_with("suppressionlist@") {
            "OnAccountSuppressionList"
        } else {
            "General"
        };
        return (
            "Bounce",
            json!({ "bounce": {
                "bounceType": "Permanent",
                "bounceSubType": sub_type,
                "bouncedRecipients": [{ "emailAddress": recipient }],
                "timestamp": timestamp,
            }}),
        );
    }

    if recipient.contains("complaint") {
        return (
            "Complaint",
            json!({ "complaint": {
                "complainedRecipients": [{ "emailAddress": recipient }],
                "timestamp": timestamp,
            }}),
        );
    }

    (
        "Delivery",
        json!({ "delivery": { "recipients": [recipient], "timestamp": timestamp } }),
    )
}

fn sns_notification(
    target: &Target,
    email: &OutgoingEmail,
    message_id: &str,
    event_type: &str,
    detail: serde_json::Value,
) -> QueueMessage {
    let mut tags: serde_json::Map<String, serde_json::Value> = email
        .tags
        .iter()
        .map(|(name, value)| (name.clone(), json!([value])))
        .collect();
    tags.insert("ses:configuration-set".to_owned(), json!([email.configuration_set]));

    let mut event = json!({
        "eventType": event_type,
        "mail": {
            "timestamp": laravel::now().timestamp().to_string(),
            "messageId": message_id,
            "source": email.from,
            "destination": email.recipients().collect::<Vec<_>>(),
            "tags": tags,
        },
    });
    if let (Some(event), Some(detail)) = (event.as_object_mut(), detail.as_object()) {
        event.extend(detail.clone());
    }

    let sns_id = str::uuid7().to_string();
    let body = json!({
        "Type": "Notification",
        "MessageId": sns_id,
        "TopicArn": format!("arn:aws:sns:{}:{ACCOUNT_ID}:sesame-events", target.region),
        "Message": event.to_string(),
        "Timestamp": laravel::now().timestamp().to_string(),
    });

    QueueMessage {
        message_id: str::uuid7().to_string(),
        receipt_handle: String::new(),
        body: body.to_string(),
    }
}

#[async_trait]
impl Dns for FakeAws {
    async fn lookup(&self, record_type: RecordType, host: &str) -> laravel::Result<Vec<String>> {
        let host = host.trim_end_matches('.').to_lowercase();
        let state = self.state();

        Ok(state
            .identities
            .iter()
            .filter(|((_, name), identity)| !name.contains('@') && identity.published(name))
            .flat_map(|((region, name), identity)| {
                ExpectedRecord::for_domain(name, region, &dkim_tokens(name), DKIM_ZONE)
                    .into_iter()
                    .filter(|record| {
                        identity.mail_from_domain.is_some() || record.host != Identity::mail_from_for(name)
                    })
            })
            .filter(|record| record.record_type == record_type && record.host == host)
            .map(|record| match record.priority {
                Some(priority) => format!("{priority} {}", record.value),
                None => record.value,
            })
            .collect())
    }
}
