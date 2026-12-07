use laravel::config::Section;
use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::config::Sesame;
use crate::http::handlers::{aws_connections, settings};
use crate::models::{AwsConnection, AwsConnectionPolicy, Workspace};

#[laravel::input]
#[validate(authorize(AwsConnectionPolicy::manage, route("workspace")))]
pub struct EnableRegion {
    #[validate(required)]
    region: String,
}

/// Turns on another SES region of the connected account. It starts in the sandbox until AWS grants production access.
pub async fn store(
    workspace: Workspace,
    sesame: Section<Sesame>,
    Valid(form): Valid<EnableRegion>,
) -> laravel::Result<Redirect> {
    let Some(connection) = AwsConnection::of_workspace(&workspace).await? else {
        invalid!(region => "Connect your AWS account first.");
    };
    if !sesame.offered_regions().contains(&form.region) {
        invalid!(region => format!("Sesame doesn't send from {}.", form.region));
    }
    let mut regions: Vec<String> = connection
        .sorted_regions()
        .await?
        .into_iter()
        .map(|region| region.region)
        .collect();
    if regions.contains(&form.region) {
        invalid!(region => format!("{} is already enabled.", form.region));
    }

    regions.push(form.region.clone());
    aws_connections::connect(&workspace, &connection, regions, false).await?;
    inertia::flash("toast", format!("Enabling {}…", form.region))?;

    Ok(redirect!(settings::show, &workspace))
}
