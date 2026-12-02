use laravel::container::Inject;
use laravel::model::{create, update};
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{Run, workflow};

use crate::models::{
    AwsConnection, ConnectionRegion, ProvisionStep, WiringStatus, WorkspaceRegion, WorkspaceRegionStatus,
};
use crate::services::aws::{EventQueue, QueueRef, QueueSpec, SesGateway, THROTTLED_STEP_TRIES};
use crate::workflows::{ProvisionWorkspaceRegion, failure_message};

const EVENTS: &str = "sesame-events";
const DEAD_LETTERS: &str = "sesame-events-dlq";

#[derive(Queueable)]
pub struct WireRegion {
    pub connection_region_id: Uuid,
    pub credential_version: i32,
}

#[workflow(name = "aws.wire_region")]
impl WireRegion {
    async fn handle(self, run: &Run, sqs: Inject<dyn EventQueue>, ses: Inject<dyn SesGateway>) -> laravel::Result<()> {
        let topic_arn = run.step("create topic", self.create_topic(&*sqs)).await?;
        let dead_letters = run
            .step(
                "create dead-letter queue",
                self.create_queue(&*sqs, DEAD_LETTERS, None, None),
            )
            .await?;
        let queue = run
            .step(
                "create queue",
                self.create_queue(&*sqs, EVENTS, Some(dead_letters.arn), Some(topic_arn.clone())),
            )
            .await?;
        run.step("subscribe", self.subscribe(&*sqs, &topic_arn, &queue.arn))
            .await?;
        run.step("enable account suppression", self.enable_suppression(&*ses))
            .tries(THROTTLED_STEP_TRIES)
            .await?;
        run.step("mark wired", self.mark_wired()).await?;
        run.step("provision workspace", self.provision_workspace()).await?;

        Ok(())
    }

    async fn failed(self, error: &laravel::Error) -> laravel::Result<()> {
        let Some(mut region) = ConnectionRegion::find(self.connection_region_id).await? else {
            return Ok(());
        };
        let connection = AwsConnection::find_or_fail(region.aws_connection_id).await?;
        if connection.credential_version != self.credential_version {
            return Ok(());
        }

        update!(region {
            wiring_status: WiringStatus::Failed,
            wiring_error: Some(failure_message(error)),
        })
        .await
        .map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!(
            "aws.wire_region.{}.v{}",
            self.connection_region_id, self.credential_version
        )
    }

    async fn load(&self) -> laravel::Result<(ConnectionRegion, AwsConnection)> {
        let region = ConnectionRegion::find_or_fail(self.connection_region_id).await?;
        let connection = AwsConnection::current(region.aws_connection_id, self.credential_version).await?;

        Ok((region, connection))
    }

    async fn create_topic(&self, sqs: &dyn EventQueue) -> laravel::Result<String> {
        let (mut region, connection) = self.load().await?;
        let target = connection.target(&region.region);

        let topic_arn = ProvisionStep::track(
            connection.subject(),
            format!("sns:CreateTopic {EVENTS} · {}", region.region),
            async { sqs.create_topic(&target, EVENTS).await },
            |_| None,
        )
        .await?;

        update!(region {
            topic_arn: Some(topic_arn.clone()),
        })
        .await?;

        Ok(topic_arn)
    }

    async fn create_queue(
        &self,
        sqs: &dyn EventQueue,
        name: &str,
        dead_letter_arn: Option<String>,
        publisher_topic_arn: Option<String>,
    ) -> laravel::Result<QueueRef> {
        let (mut region, connection) = self.load().await?;
        let target = connection.target(&region.region);
        let spec = QueueSpec {
            name: name.to_owned(),
            dead_letter_arn,
            publisher_topic_arn,
        };

        let queue = ProvisionStep::track(
            connection.subject(),
            format!("sqs:CreateQueue {name} · {}", region.region),
            async { sqs.create_queue(&target, &spec).await },
            |_| None,
        )
        .await?;

        if name == EVENTS {
            update!(region {
                queue_url: Some(queue.url.clone()),
                queue_arn: Some(queue.arn.clone()),
            })
            .await?;
        }

        Ok(queue)
    }

    async fn subscribe(&self, sqs: &dyn EventQueue, topic_arn: &str, queue_arn: &str) -> laravel::Result<()> {
        let (mut region, connection) = self.load().await?;
        let target = connection.target(&region.region);

        let subscription_arn = ProvisionStep::track(
            connection.subject(),
            format!("sns:Subscribe {EVENTS} → {EVENTS} · {}", region.region),
            async { sqs.subscribe(&target, topic_arn, queue_arn).await },
            |_| None,
        )
        .await?;

        update!(region {
            subscription_arn: Some(subscription_arn),
        })
        .await
        .map(drop)
    }

    async fn enable_suppression(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let (region, connection) = self.load().await?;
        let target = connection.target(&region.region);

        ProvisionStep::track(
            connection.subject(),
            format!("ses:PutAccountSuppressionAttributes · {}", region.region),
            async { ses.enable_account_suppression(&target).await },
            |_| Some("bounces and complaints".to_owned()),
        )
        .await
    }

    async fn mark_wired(&self) -> laravel::Result<()> {
        let (mut region, _) = self.load().await?;

        update!(region {
            wiring_status: WiringStatus::Ready,
            wiring_error: None::<String>,
        })
        .await
        .map(drop)
    }

    async fn provision_workspace(&self) -> laravel::Result<()> {
        let (region, connection) = self.load().await?;
        let Some(workspace_id) = connection.workspace_id else {
            return Ok(());
        };

        let workspace_region = WorkspaceRegion::update_or_create(
            WorkspaceRegion::workspace_id.eq(workspace_id) & WorkspaceRegion::region.eq(&region.region),
            create!(WorkspaceRegion {
                connection_region_id: region.id,
                status: WorkspaceRegionStatus::Provisioning,
                provision_error: None::<String>,
                ..
            }),
        )
        .await?;

        let provision = ProvisionWorkspaceRegion {
            workspace_region_id: workspace_region.id,
            credential_version: self.credential_version,
        };
        let key = provision.unique_key();
        provision.start().unique(key).await.map(drop)
    }
}
