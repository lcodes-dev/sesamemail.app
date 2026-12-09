use laravel::console::{Console, command};
use laravel::container::Inject;
use laravel::storage;

use crate::onboarding::{Onboarding, TOPIC};
use crate::services::aws::{AwsIdentity, EventQueue, QueueSpec, Target, iam};

/// Publish the CloudFormation template that "Open the AWS console" links to, and set up the topic its stacks
/// report back to in every offered region. The bucket's policy must make the template object publicly readable.
#[command("aws:publish-template")]
pub async fn aws_publish_template(
    console: &mut Console,
    identity: Inject<dyn AwsIdentity>,
    queue: Inject<dyn EventQueue>,
) -> laravel::Result<u8> {
    let Some(onboarding) = Onboarding::of_server(&*identity).await? else {
        console.error("Set AWS_TEMPLATE_BUCKET and give this server AWS credentials of its own first.");
        return Ok(1);
    };

    let template = iam::cloudformation_template(iam::partition(&onboarding.principal), "", "", "");
    storage::disk("aws_templates")?
        .put(&iam::template_name(), template)
        .await?;

    console.line(format!("Published {}", onboarding.template_url));

    for region in &onboarding.regions {
        let target = Target::workload(region);
        let topic_arn = queue.create_topic(&target, TOPIC).await?;
        queue.open_topic(&target, &topic_arn).await?;
        let spec = QueueSpec {
            name: TOPIC.to_owned(),
            dead_letter_arn: None,
            publisher_topic_arn: Some(topic_arn.clone()),
        };
        let callbacks = queue.create_queue(&target, &spec).await?;
        queue.subscribe(&target, &topic_arn, &callbacks.arn).await?;
        console.line(format!("Stacks in {region} report to {topic_arn}"));
    }

    Ok(0)
}
