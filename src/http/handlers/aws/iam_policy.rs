use laravel::container::Inject;
use laravel::http::Download;

use crate::services::aws::{AwsIdentity, iam};

pub async fn show(identity: Inject<dyn AwsIdentity>) -> laravel::Result<Download> {
    let caller = identity.workload_identity().await?;
    let partition = caller.as_ref().map_or("aws", |caller| iam::partition(&caller.arn));

    Ok(Download::new(
        "sesame-policy.json",
        serde_json::to_string_pretty(&iam::policy(partition))?,
    ))
}
