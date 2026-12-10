use std::time::Duration;

use laravel::cache;
use laravel::container::Inject;
use laravel::http::client;
use laravel::model::update;
use laravel::prelude::*;
use laravel::task;
use serde::Deserialize;
use serde_json::json;

use crate::actions;
use crate::config::Sesame;
use crate::models::{AwsConnection, ConnectionStatus, CredentialMode};
use crate::services::aws::{AwsIdentity, EventQueue, QueueMessage, Target, iam};
use crate::workflows::ConnectAws;

/// The topic customers' stacks report to, and the queue Sesame reads it from, in Sesame's own account. There's
/// one of each in every offered region, because a stack can only report to a topic in its own region.
pub const TOPIC: &str = "sesame-onboarding";
const EXPIRED: &str = "This link has expired. Start again from Sesame.";
const WAIT: Duration = Duration::from_secs(10);
const BATCH: u8 = 10;

/// One-click connection through CloudFormation quick-create. Only offered once the template is published
/// (`AWS_TEMPLATE_BUCKET`) and the server has AWS credentials of its own for customers' roles to trust.
pub struct Onboarding {
    pub regions: Vec<String>,
    pub principal: String,
    pub template_url: String,
    account: String,
}

impl Onboarding {
    pub async fn of_server(identity: &dyn AwsIdentity) -> laravel::Result<Option<Self>> {
        let sesame = laravel::config().section::<Sesame>().clone();
        let Some(bucket_url) = sesame.template_bucket_url() else {
            return Ok(None);
        };
        let Some(caller) = identity.workload_identity().await? else {
            return Ok(None);
        };

        Ok(Some(Self {
            regions: sesame.offered_regions(),
            template_url: format!("{bucket_url}/{}", iam::template_name()),
            principal: iam::principal_arn(&caller.arn),
            account: caller.account_id,
        }))
    }

    pub fn topic_arn(&self, region: &str) -> String {
        format!(
            "arn:{}:sns:{region}:{}:{TOPIC}",
            iam::partition(&self.principal),
            self.account
        )
    }

    pub fn queue_url(&self, region: &str) -> String {
        format!("https://sqs.{region}.amazonaws.com/{}/{TOPIC}", self.account)
    }

    /// The console's prefilled "Create stack" page, in the region the customer sends from.
    pub fn launch_url(&self, region: &str, stack_name: &str, external_id: &str) -> String {
        let query = form_urlencoded::Serializer::new(String::new())
            .append_pair("templateURL", &self.template_url)
            .append_pair("stackName", stack_name)
            .append_pair("param_SesamePrincipal", &self.principal)
            .append_pair("param_ExternalId", external_id)
            .append_pair("param_CallbackTopic", &self.topic_arn(region))
            .finish();

        format!("{}#/stacks/create/review?{query}", console(region))
    }

    /// Where to give a role made from an older template the permissions newer features need, if it needs them.
    pub fn update_permissions_url(&self, connection: &AwsConnection) -> Option<String> {
        connection
            .stack_id
            .as_deref()
            .filter(|_| connection.permissions_outdated())
            .map(|stack_id| self.update_url(stack_id))
    }

    /// The console's "Update stack" page with the current template, for roles made from an older one.
    pub fn update_url(&self, stack_id: &str) -> String {
        let query = form_urlencoded::Serializer::new(String::new())
            .append_pair("stackId", stack_id)
            .append_pair("templateURL", &self.template_url)
            .finish();

        format!("{}#/stacks/update/template?{query}", console(stack_region(stack_id)))
    }
}

fn console(region: &str) -> String {
    format!("https://{region}.console.aws.amazon.com/cloudformation/home?region={region}")
}

/// Stack IDs are ARNs: `arn:aws:cloudformation:<region>:<account>:stack/<name>/<id>`.
fn stack_region(stack_id: &str) -> &str {
    stack_id.split(':').nth(3).unwrap_or_default()
}

/// The `onboarding.ingest` tick: answers the custom-resource requests customers' stacks post.
pub async fn poll(queue: Inject<dyn EventQueue>, identity: Inject<dyn AwsIdentity>) -> laravel::Result<()> {
    let Some(onboarding) = Onboarding::of_server(&*identity).await? else {
        return Ok(());
    };

    let lock = cache::lock("onboarding:ingest", 1.minutes())?;
    lock.get(async || {
        let regions = onboarding.regions.clone();
        task::map(regions, onboarding.regions.len().max(1), async |region| {
            poll_region(&*queue, &*identity, &onboarding, &region).await
        })
        .await
    })
    .await
    .map(drop)
}

async fn poll_region(
    queue: &dyn EventQueue,
    identity: &dyn AwsIdentity,
    onboarding: &Onboarding,
    region: &str,
) -> laravel::Result<()> {
    let (target, queue_url) = (Target::workload(region), onboarding.queue_url(region));
    let messages = queue.receive(&target, &queue_url, BATCH, WAIT).await?;

    let mut handled = Vec::new();
    for message in messages {
        if let Some(request) = StackRequest::from_message(&message) {
            answer(identity, &request).await?;
        }
        handled.push(message.receipt_handle);
    }
    if !handled.is_empty() {
        queue.delete(&target, &queue_url, &handled).await?;
    }
    Ok(())
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "PascalCase")]
struct StackRequest {
    request_type: RequestType,
    #[serde(rename = "ResponseURL")]
    response_url: String,
    stack_id: String,
    request_id: String,
    logical_resource_id: String,
    physical_resource_id: Option<String>,
    resource_properties: StackConnection,
}

#[derive(Debug, Deserialize)]
enum RequestType {
    Create,
    Update,
    Delete,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "PascalCase")]
struct StackConnection {
    role_arn: String,
    external_id: String,
    template_version: String,
}

impl StackRequest {
    /// Anyone may publish to the topic, so a request whose answer would go anywhere but AWS is dropped.
    fn from_message(message: &QueueMessage) -> Option<Self> {
        #[derive(Deserialize)]
        struct Envelope {
            #[serde(rename = "Message")]
            message: String,
        }

        let envelope: Envelope = serde_json::from_str(&message.body).ok()?;
        let request: Self = serde_json::from_str(&envelope.message).ok()?;
        let host = request
            .response_url
            .strip_prefix("https://")?
            .split(['/', '?', '#'])
            .next()?;
        let plain = host
            .chars()
            .all(|char| char.is_ascii_alphanumeric() || matches!(char, '.' | '-'));

        (plain && host.ends_with(".amazonaws.com")).then_some(request)
    }
}

async fn answer(identity: &dyn AwsIdentity, request: &StackRequest) -> laravel::Result<()> {
    let outcome = match request.request_type {
        RequestType::Create | RequestType::Update => connect(identity, request).await?,
        RequestType::Delete => forget(request).await.map(Ok)?,
    };

    respond(request, outcome).await
}

/// The stack made a role: Sesame takes it as the connection's credentials once it can actually assume it.
async fn connect(identity: &dyn AwsIdentity, request: &StackRequest) -> laravel::Result<Result<(), String>> {
    let stack = &request.resource_properties;
    let Some(mut connection) = AwsConnection::by_external_id(&stack.external_id).await? else {
        return Ok(Err(EXPIRED.to_owned()));
    };

    let fresh =
        connection.role_arn.as_deref() != Some(&stack.role_arn) || connection.status == ConnectionStatus::Failed;
    if fresh {
        let credential_version = connection.credential_version + 1;
        update!(connection {
            credential_mode: CredentialMode::AssumeRole,
            role_arn: Some(stack.role_arn.clone()),
            credential_version: credential_version,
            credentials_saved_at: Some(laravel::now().timestamp()),
            status: ConnectionStatus::Pending,
            last_error: None::<String>,
        })
        .await?;
    }
    update!(connection {
        stack_id: Some(request.stack_id.clone()),
        template_version: stack.template_version.parse::<i32>().ok(),
    })
    .await?;

    if let Err(error) = identity
        .caller_identity(&connection.target(stack_region(&request.stack_id)))
        .await
    {
        update!(connection {
            status: ConnectionStatus::Failed,
            last_error: Some(error.to_string()),
        })
        .await?;
        return Ok(Err(format!("Sesame couldn't assume the role: {error}")));
    }
    if fresh {
        ConnectAws::begin(&connection, connection.region_names().await?).await?;
    }
    actions::identities::retry_receiving(&connection).await?;

    Ok(Ok(()))
}

/// Deleting the stack deletes the role, so the connection can no longer work.
async fn forget(request: &StackRequest) -> laravel::Result<()> {
    let Some(mut connection) = AwsConnection::by_external_id(&request.resource_properties.external_id).await? else {
        return Ok(());
    };
    if connection.role_arn.is_none() || connection.role_arn != request.physical_resource_id {
        return Ok(());
    }

    update!(connection {
        status: ConnectionStatus::Failed,
        last_error: Some("the Sesame role was deleted in AWS".to_owned()),
    })
    .await
    .map(drop)
}

/// CloudFormation waits for the answer at a presigned S3 URL, signed without a content type.
async fn respond(request: &StackRequest, outcome: Result<(), String>) -> laravel::Result<()> {
    let physical_resource_id = match request.request_type {
        RequestType::Delete => request.physical_resource_id.clone().unwrap_or_default(),
        _ => request.resource_properties.role_arn.clone(),
    };
    let body = json!({
        "Status": if outcome.is_ok() { "SUCCESS" } else { "FAILED" },
        "Reason": outcome.err().unwrap_or_default(),
        "PhysicalResourceId": physical_resource_id,
        "StackId": request.stack_id,
        "RequestId": request.request_id,
        "LogicalResourceId": request.logical_resource_id,
    });

    client::put(&request.response_url)
        .body(body.to_string(), "")
        .ensure_successful()
        .await?;

    Ok(())
}
