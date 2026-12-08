use laravel::container::Inject;
use laravel::http::Download;
use laravel::prelude::*;

use crate::services::aws::{AwsIdentity, iam};

#[laravel::query]
pub struct TemplateQuery {
    #[validate(regex(r"\A[A-Za-z0-9_+=,.@:/-]{2,256}\z"))]
    external_id: String,
}

pub async fn show(identity: Inject<dyn AwsIdentity>, Query(query): Query<TemplateQuery>) -> laravel::Result<Download> {
    let Some(caller) = identity.workload_identity().await? else {
        laravel::abort!(
            404,
            "This server has no AWS credentials of its own, so it can't assume a role."
        );
    };

    let principal = iam::principal_arn(&caller.arn);
    let template = iam::cloudformation_template(iam::partition(&principal), &principal, &query.external_id, "");

    Ok(Download::new(iam::template_name(), template))
}
