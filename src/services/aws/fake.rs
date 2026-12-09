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
    EventDestination, EventQueue, ListedIdentity, MailFromStatus, MailReceiving, OutgoingEmail,
    ProductionAccessRequest, QueueMessage, QueueRef, QueueSpec, ReceiptRule, ReviewStatus, SendOutcome, SesAccount,
    SesGateway, Target,
};
use crate::models::{ExpectedRecord, Identity, RecordType};
use crate::services::dns::Dns;

pub const ACCOUNT_ID: &str = "123456789012";
const VERIFICATION_DELAY: SignedDuration = SignedDuration::from_secs(20);
const REVIEW_DELAY: SignedDuration = SignedDuration::from_secs(60);
const DKIM_ZONE: &str = "dkim.amazonses.com";
const EVENTS: &str = "sesame-events";
const INBOUND: &str = "sesame-inbound";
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
    root: bool,
    identities: HashMap<(String, String), FakeIdentity>,
    configuration_sets: HashMap<(String, String), HashMap<String, EventDestination>>,
    /// Keyed by queue URL.
    queues: HashMap<String, VecDeque<QueueMessage>>,
    in_flight: HashMap<String, (String, QueueMessage, Timestamp)>,
    reviews: HashMap<String, FakeReview>,
    account_suppressions: HashMap<String, Vec<AccountSuppression>>,
    sent: Vec<OutgoingEmail>,
    /// Recipients sent to, by region, as SES counts them against the daily quota.
    sent_24h: HashMap<String, f64>,
    active_rule_sets: HashMap<String, String>,
    receipt_rules: HashMap<(String, String), Vec<ReceiptRule>>,
    objects: HashMap<(String, String), Vec<u8>>,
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
            if let Some((queue_url, message, _)) = self.in_flight.remove(&handle) {
                self.queues.entry(queue_url).or_default().push_back(message);
            }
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

    /// Credentials from now on belong to the account's root user.
    pub fn as_root(&self) {
        self.state().root = true;
    }

    /// Stands in for SNS delivering a message to one of this account's queues, such as CloudFormation
    /// posting a custom-resource request to Sesame's onboarding topic.
    pub fn deliver(&self, region: &str, queue: &str, message: &serde_json::Value) {
        let body = json!({
            "Type": "Notification",
            "MessageId": str::uuid7().to_string(),
            "TopicArn": format!("arn:aws:sns:{region}:{ACCOUNT_ID}:{queue}"),
            "Message": message.to_string(),
        });
        let message = QueueMessage {
            message_id: str::uuid7().to_string(),
            receipt_handle: String::new(),
            body: body.to_string(),
        };

        self.state()
            .queues
            .entry(queue_url(region, queue))
            .or_default()
            .push_back(message);
    }

    /// Stands in for someone emailing `recipient`: SES receives it when a receipt rule covers the recipient's
    /// domain, as the real one would once its MX points at SES. Headers like `X-Fake-Spam: yes` pick the verdicts.
    pub fn receive_email(&self, region: &str, recipient: &str, raw: &str) -> bool {
        let domain = recipient
            .rsplit_once('@')
            .map_or("", |(_, domain)| domain)
            .to_lowercase();
        let rule = {
            let state = self.state();
            let Some(set) = state.active_rule_sets.get(region) else {
                return false;
            };
            state
                .receipt_rules
                .get(&(region.to_owned(), set.clone()))
                .and_then(|rules| rules.iter().find(|rule| rule.recipients.contains(&domain)).cloned())
        };
        let Some(rule) = rule else {
            return false;
        };

        let key = format!("{}{}", rule.prefix, str::uuid7());
        self.state()
            .objects
            .insert((rule.bucket.clone(), key.clone()), raw.as_bytes().to_vec());
        let verdict = |header: &str| json!({ "status": if raw.contains(header) { "FAIL" } else { "PASS" } });
        let notification = json!({
            "notificationType": "Received",
            "receipt": {
                "recipients": [recipient],
                "spamVerdict": verdict("X-Fake-Spam:"),
                "virusVerdict": verdict("X-Fake-Virus:"),
                "spfVerdict": verdict("X-Fake-Spf-Fail:"),
                "dkimVerdict": verdict("X-Fake-Dkim-Fail:"),
                "dmarcVerdict": verdict("X-Fake-Dmarc-Fail:"),
                "action": { "type": "S3", "topicArn": rule.topic_arn, "bucketName": rule.bucket, "objectKey": key },
            },
            "mail": { "messageId": str::uuid7().to_string(), "destination": [recipient] },
        });
        self.deliver(region, INBOUND, &notification);

        true
    }

    pub fn receipt_rule(&self, region: &str, name: &str) -> Option<ReceiptRule> {
        let state = self.state();
        let set = state.active_rule_sets.get(region)?;

        state
            .receipt_rules
            .get(&(region.to_owned(), set.clone()))?
            .iter()
            .find(|rule| rule.name == name)
            .cloned()
    }

    /// Stands in for an account that already received email with a rule set of its own.
    pub fn with_active_rule_set(&self, region: &str, name: &str) {
        self.state().active_rule_sets.insert(region.to_owned(), name.to_owned());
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
        let state = self.call("sts:GetCallerIdentity", target).await?;

        Ok(match state.root {
            true => CallerIdentity {
                account_id: ACCOUNT_ID.to_owned(),
                arn: format!("arn:aws:iam::{ACCOUNT_ID}:root"),
            },
            false => caller(),
        })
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
            sent_24h: state.sent_24h.get(&target.region).copied().unwrap_or_default(),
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

    async fn email_identities(&self, target: &Target) -> laravel::Result<Vec<ListedIdentity>> {
        let state = self.call("ses:ListEmailIdentities", target).await?;
        let mut listed: Vec<ListedIdentity> = state
            .identities
            .keys()
            .filter(|(region, _)| *region == target.region)
            .filter_map(|(_, name)| self.identity(&state, target, name))
            .map(|identity| ListedIdentity {
                name: identity.name,
                verified: identity.verified,
            })
            .collect();
        listed.sort_by(|a, b| a.name.cmp(&b.name));

        Ok(listed)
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
        let queue = state.queues.entry(queue_url(&target.region, EVENTS)).or_default();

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
        state
            .account_suppressions
            .entry(target.region.clone())
            .or_default()
            .extend(suppressed);

        *state.sent_24h.entry(target.region.clone()).or_default() += email.recipients().count() as f64;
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

    async fn open_topic(&self, target: &Target, _topic_arn: &str) -> laravel::Result<()> {
        self.call("sns:SetTopicAttributes", target).await.map(drop)
    }

    async fn create_queue(&self, target: &Target, queue: &QueueSpec) -> laravel::Result<QueueRef> {
        drop(self.call("sqs:CreateQueue", target).await?);

        Ok(QueueRef {
            url: queue_url(&target.region, &queue.name),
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
        queue_url: &str,
        max: u8,
        _wait: Duration,
    ) -> laravel::Result<Vec<QueueMessage>> {
        let mut state = self.call("sqs:ReceiveMessage", target).await?;
        let now = laravel::now().timestamp();
        state.redeliver_expired(now);

        let queue = state.queues.entry(queue_url.to_owned()).or_default();
        let mut messages: Vec<QueueMessage> = (0..max).map_while(|_| queue.pop_front()).collect();

        for message in &mut messages {
            message.receipt_handle = str::random(32);
            let entry = (queue_url.to_owned(), message.clone(), now);
            state.in_flight.insert(message.receipt_handle.clone(), entry);
        }

        Ok(messages)
    }

    async fn depth(&self, target: &Target, queue_url: &str) -> laravel::Result<u64> {
        let state = self.call("sqs:GetQueueAttributes", target).await?;
        let waiting = state.queues.get(queue_url).map_or(0, VecDeque::len);

        Ok(waiting as u64)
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

#[async_trait]
impl MailReceiving for FakeAws {
    async fn create_inbound_bucket(&self, target: &Target, _bucket: &str, _account_id: &str) -> laravel::Result<()> {
        self.call("s3:CreateBucket", target).await.map(drop)
    }

    async fn allow_ses_publish(&self, target: &Target, _topic_arn: &str, _account_id: &str) -> laravel::Result<()> {
        self.call("sns:SetTopicAttributes", target).await.map(drop)
    }

    async fn active_rule_set(&self, target: &Target) -> laravel::Result<Option<String>> {
        let state = self.call("ses:DescribeActiveReceiptRuleSet", target).await?;

        Ok(state.active_rule_sets.get(&target.region).cloned())
    }

    async fn activate_rule_set(&self, target: &Target, name: &str) -> laravel::Result<()> {
        let mut state = self.call("ses:SetActiveReceiptRuleSet", target).await?;
        state.active_rule_sets.insert(target.region.clone(), name.to_owned());

        Ok(())
    }

    async fn put_receipt_rule(&self, target: &Target, rule_set: &str, rule: &ReceiptRule) -> laravel::Result<()> {
        let mut state = self.call("ses:CreateReceiptRule", target).await?;
        let rules = state
            .receipt_rules
            .entry((target.region.clone(), rule_set.to_owned()))
            .or_default();
        rules.retain(|existing| existing.name != rule.name);
        rules.push(rule.clone());

        Ok(())
    }

    async fn delete_receipt_rule(&self, target: &Target, rule_set: &str, name: &str) -> laravel::Result<()> {
        let mut state = self.call("ses:DeleteReceiptRule", target).await?;
        if let Some(rules) = state
            .receipt_rules
            .get_mut(&(target.region.clone(), rule_set.to_owned()))
        {
            rules.retain(|rule| rule.name != name);
        }

        Ok(())
    }

    async fn inbound_object(&self, target: &Target, bucket: &str, key: &str) -> laravel::Result<Vec<u8>> {
        let state = self.call("s3:GetObject", target).await?;

        state
            .objects
            .get(&(bucket.to_owned(), key.to_owned()))
            .cloned()
            .ok_or_else(|| laravel::Error::msg(format!("NoSuchKey: {key}")))
    }
}

pub fn queue_url(region: &str, name: &str) -> String {
    format!("https://sqs.{region}.amazonaws.com/{ACCOUNT_ID}/{name}")
}

fn case_id(region: &str) -> String {
    hex::encode(&Sha256::digest(format!("case:{region}").as_bytes())[..5])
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
