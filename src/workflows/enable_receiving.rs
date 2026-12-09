use laravel::container::Inject;
use laravel::model::update;
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{Run, workflow};

use crate::models::{AwsConnection, Identity, WiringStatus};
use crate::services::aws::{EventQueue, MailReceiving, QueueSpec, ReceiptRule, THROTTLED_STEP_TRIES, step_error};
use crate::workflows::failure_message;

pub const INBOUND: &str = "sesame-inbound";
const DEAD_LETTERS: &str = "sesame-inbound-dlq";
const RULE_SET: &str = "sesame";

/// Receives email for a receiving sub-domain: wires its region for receiving once (bucket, topic, queue and an
/// active rule set), then adds the sub-domain's receipt rule.
#[derive(Queueable)]
pub struct EnableReceiving {
    pub identity_id: Uuid,
}

#[workflow(name = "aws.enable_receiving")]
impl EnableReceiving {
    async fn handle(
        self,
        run: &Run,
        sqs: Inject<dyn EventQueue>,
        receiving: Inject<dyn MailReceiving>,
    ) -> laravel::Result<()> {
        run.step("wire region", self.wire_region(&*sqs, &*receiving))
            .tries(THROTTLED_STEP_TRIES)
            .await?;
        run.step("add receipt rule", self.add_rule(&*receiving))
            .tries(THROTTLED_STEP_TRIES)
            .await?;

        Ok(())
    }

    async fn failed(self, error: &laravel::Error) -> laravel::Result<()> {
        let Some(identity) = Identity::find(self.identity_id).await? else {
            return Ok(());
        };
        let mut region = identity.connection_region().first_or_fail().await?;

        update!(region {
            receiving_status: Some(WiringStatus::Failed),
            receiving_error: Some(failure_message(error)),
        })
        .await
        .map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!("aws.enable_receiving.{}", self.identity_id)
    }

    async fn wire_region(&self, sqs: &dyn EventQueue, receiving: &dyn MailReceiving) -> laravel::Result<()> {
        let identity = Identity::find_or_fail(self.identity_id).await?;
        let mut region = identity.connection_region().first_or_fail().await?;
        if region.receiving_status == Some(WiringStatus::Ready) {
            return Ok(());
        }
        let connection = AwsConnection::find_or_fail(region.aws_connection_id).await?;
        let target = connection.target(&region.region);
        let account_id = connection.account_id.clone().unwrap_or_default();
        let bucket = format!("sesame-inbound-{account_id}-{}", region.region);

        update!(region {
            receiving_status: Some(WiringStatus::Pending),
            receiving_error: None::<String>,
        })
        .await?;

        receiving
            .create_inbound_bucket(&target, &bucket, &account_id)
            .await
            .map_err(step_error)?;
        let topic_arn = sqs.create_topic(&target, INBOUND).await.map_err(step_error)?;
        receiving
            .allow_ses_publish(&target, &topic_arn, &account_id)
            .await
            .map_err(step_error)?;
        let dead_letters = sqs
            .create_queue(&target, &queue(DEAD_LETTERS, None, None))
            .await
            .map_err(step_error)?;
        let queue = sqs
            .create_queue(
                &target,
                &queue(INBOUND, Some(dead_letters.arn), Some(topic_arn.clone())),
            )
            .await
            .map_err(step_error)?;
        sqs.subscribe(&target, &topic_arn, &queue.arn)
            .await
            .map_err(step_error)?;

        let rule_set = match receiving.active_rule_set(&target).await.map_err(step_error)? {
            Some(active) => active,
            None => {
                receiving
                    .activate_rule_set(&target, RULE_SET)
                    .await
                    .map_err(step_error)?;
                RULE_SET.to_owned()
            }
        };

        update!(region {
            receiving_status: Some(WiringStatus::Ready),
            inbound_bucket: Some(bucket),
            inbound_queue_url: Some(queue.url),
            inbound_rule_set: Some(rule_set),
            inbound_topic_arn: Some(topic_arn),
        })
        .await
        .map(drop)
    }

    async fn add_rule(&self, receiving: &dyn MailReceiving) -> laravel::Result<()> {
        let identity = Identity::find_or_fail(self.identity_id).await?;
        let region = identity.connection_region().first_or_fail().await?;
        let (Some(rule_set), Some(bucket), Some(topic_arn)) = (
            &region.inbound_rule_set,
            &region.inbound_bucket,
            &region.inbound_topic_arn,
        ) else {
            return Err(laravel::Error::msg("the region isn't wired for receiving yet"));
        };

        receiving
            .put_receipt_rule(
                &identity.target(),
                rule_set,
                &receipt_rule(&identity, bucket, topic_arn),
            )
            .await
            .map_err(step_error)
    }
}

pub fn rule_name(identity: &Identity) -> String {
    format!("sesame-{}", identity.name.replace('.', "-"))
}

fn receipt_rule(identity: &Identity, bucket: &str, topic_arn: &str) -> ReceiptRule {
    ReceiptRule {
        name: rule_name(identity),
        recipients: vec![identity.name.clone()],
        bucket: bucket.to_owned(),
        prefix: format!("{}/", identity.workspace_id),
        topic_arn: topic_arn.to_owned(),
    }
}

fn queue(name: &str, dead_letter_arn: Option<String>, publisher_topic_arn: Option<String>) -> QueueSpec {
    QueueSpec {
        name: name.to_owned(),
        dead_letter_arn,
        publisher_topic_arn,
    }
}
