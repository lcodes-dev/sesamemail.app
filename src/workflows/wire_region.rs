use laravel::container::Inject;
use laravel::model::update;
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{Run, workflow};

use crate::models::{AwsConnection, ConnectionRegion, ProvisionStep, WiringStatus, Workspace};
use crate::services::aws::{EventDestination, EventQueue, QueueRef, QueueSpec, SesGateway, THROTTLED_STEP_TRIES};
use crate::workflows::failure_message;

const EVENTS: &str = "sesame-events";
const DEAD_LETTERS: &str = "sesame-events-dlq";
const TRANSACTIONAL_EVENTS: [&str; 7] = [
    "SEND",
    "REJECT",
    "BOUNCE",
    "COMPLAINT",
    "DELIVERY",
    "DELIVERY_DELAY",
    "RENDERING_FAILURE",
];
const ENGAGEMENT_EVENTS: [&str; 2] = ["OPEN", "CLICK"];

/// Wires a region of the workspace's AWS account: the event topic and queue, account suppression, and the
/// workspace's two configuration sets, marketing also tracking opens and clicks.
#[derive(Queueable)]
pub struct WireRegion {
    pub connection_region_id: Uuid,
    pub credential_version: i32,
}

#[derive(Clone, Copy)]
enum Stream {
    Transactional,
    Marketing,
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
        for stream in [Stream::Transactional, Stream::Marketing] {
            run.step(
                format!("create {} configuration set", stream.label()),
                self.create_configuration_set(&*ses, stream),
            )
            .tries(THROTTLED_STEP_TRIES)
            .await?;
            run.step(
                format!("put {} event destination", stream.label()),
                self.put_event_destination(&*ses, stream, &topic_arn),
            )
            .tries(THROTTLED_STEP_TRIES)
            .await?;
        }
        run.step("mark wired", self.mark_wired()).await?;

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

    async fn create_configuration_set(&self, ses: &dyn SesGateway, stream: Stream) -> laravel::Result<()> {
        let (mut region, connection) = self.load().await?;
        let workspace = Workspace::find_or_fail(region.workspace_id).await?;
        let name = stream.configuration_set(&workspace);

        ProvisionStep::track(
            connection.subject(),
            format!("ses:CreateConfigurationSet {name} · {}", region.region),
            async {
                ses.create_configuration_set(&connection.target(&region.region), &name)
                    .await
            },
            |_| None,
        )
        .await?;

        match stream {
            Stream::Transactional => update!(region { config_set: Some(name) }).await?,
            Stream::Marketing => {
                update!(region {
                    mktg_config_set: Some(name)
                })
                .await?
            }
        };

        Ok(())
    }

    async fn put_event_destination(
        &self,
        ses: &dyn SesGateway,
        stream: Stream,
        topic_arn: &str,
    ) -> laravel::Result<()> {
        let (region, connection) = self.load().await?;
        let workspace = Workspace::find_or_fail(region.workspace_id).await?;
        let configuration_set = stream.configuration_set(&workspace);
        let destination = EventDestination {
            name: EVENTS.to_owned(),
            topic_arn: topic_arn.to_owned(),
            event_types: stream.event_types(),
        };

        ProvisionStep::track(
            connection.subject(),
            format!(
                "ses:CreateConfigurationSetEventDestination {configuration_set} · {}",
                region.region
            ),
            async {
                ses.put_event_destination(&connection.target(&region.region), &configuration_set, &destination)
                    .await
            },
            |_| Some(format!("→ {EVENTS}")),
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
}

impl Stream {
    fn label(self) -> &'static str {
        match self {
            Self::Transactional => "transactional",
            Self::Marketing => "marketing",
        }
    }

    fn configuration_set(self, workspace: &Workspace) -> String {
        match self {
            Self::Transactional => format!("sesame-{}", workspace.slug),
            Self::Marketing => format!("sesame-{}-mktg", workspace.slug),
        }
    }

    fn event_types(self) -> Vec<String> {
        let engagement: &[&str] = match self {
            Self::Transactional => &[],
            Self::Marketing => &ENGAGEMENT_EVENTS,
        };

        TRANSACTIONAL_EVENTS
            .iter()
            .chain(engagement)
            .map(|event| (*event).to_owned())
            .collect()
    }
}
