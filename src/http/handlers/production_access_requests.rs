use laravel::db;
use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::http::handlers::regions;
use crate::models::{
    ActorType, Audit, AwsConnection, ConnectionRegion, ConnectionRegionPolicy, RegionStatus, User, Workspace,
};
use crate::services::aws::{MailType, ProductionAccessRequest, ReviewStatus};
use crate::workflows::RequestProductionAccess;

#[laravel::input]
#[validate(authorize(ConnectionRegionPolicy::request_access, route("workspace")))]
pub struct NewRequest {
    #[validate(required)]
    region: String,
    #[validate(required)]
    mail_type: MailType,
    #[validate(required, url, max_length(255), label = "website URL")]
    website_url: String,
    #[validate(required, min_length(60), max_length(5000), label = "use case")]
    use_case: String,
    #[validate(max_items(4), distinct, each(email).label("contact"))]
    contacts: Vec<String>,
    #[validate(accepted.message("AWS asks you to confirm this."))]
    follows_aws_policy: bool,
    #[validate(accepted.message("AWS asks you to confirm this."))]
    handles_bounces: bool,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<NewRequest>,
) -> laravel::Result<Redirect> {
    let Some(connection) = AwsConnection::of_workspace(&workspace).await? else {
        invalid!(region => "Connect your AWS account first.");
    };
    let Some(mut region) = connection
        .regions()
        .filter(ConnectionRegion::region.eq(&form.region))
        .first()
        .await?
    else {
        invalid!(region => format!("{} isn't enabled for this workspace.", form.region));
    };
    if region.status != RegionStatus::Sandbox {
        invalid!(region => format!("{} isn't in the sandbox.", region.region));
    }

    let run = RequestProductionAccess {
        connection_region_id: region.id,
        credential_version: connection.credential_version,
        request: Some(ProductionAccessRequest {
            mail_type: form.mail_type,
            website_url: form.website_url.clone(),
            use_case: form.use_case.clone(),
            contacts: form.contacts,
        }),
    };
    db::transaction(async |_| {
        update!(region {
            status: RegionStatus::Review,
            pa_mail_type: Some(form.mail_type),
            pa_website_url: Some(form.website_url),
            pa_use_case: Some(form.use_case),
            pa_review_status: Some(ReviewStatus::Pending),
            pa_case_id: None::<String>,
            pa_requested_at: laravel::now(),
        })
        .await?;

        Audit {
            workspace_id: Some(workspace.id),
            target: Some(("connection_region", region.id.to_string())),
            summary: serde_json::json!({ "region": region.region, "mail_type": form.mail_type }),
            ..Audit::new((ActorType::User, Some(user.id)), "production_access.requested")
        }
        .record()
        .await?;

        let key = run.unique_key();
        run.start().unique(key).await.map(drop)
    })
    .await?;

    inertia::flash("toast", format!("Production access requested for {}.", region.region))?;

    Ok(redirect!(regions::index, &workspace))
}
