use laravel::container::Inject;
use laravel::inertia;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;

use crate::http::handlers::admin::settings;
use crate::models::{ConnectionRegion, PlatformPolicy};
use crate::services::aws::{EventQueue, Target};

#[laravel::input]
#[validate(authorize(PlatformPolicy::operate))]
pub struct Replay {
    #[validate(required)]
    connection_region_id: Uuid,
}

/// Sends a region's dead letters back through ingest, once whatever failed them is fixed.
pub async fn store(queue: Inject<dyn EventQueue>, Valid(form): Valid<Replay>) -> laravel::Result<Redirect> {
    let Some(region) = ConnectionRegion::find(form.connection_region_id).await? else {
        invalid!(connection_region_id => "That region no longer exists.");
    };
    let Some(queue_arn) = &region.queue_arn else {
        invalid!(connection_region_id => "That region has no event queue.");
    };
    let target = Target {
        connection: region.aws_connection_id,
        region: region.region.clone(),
    };
    queue.redrive(&target, &format!("{queue_arn}-dlq")).await?;

    inertia::flash("toast", format!("Replaying dead letters in {}.", region.region))?;

    Ok(redirect!(settings::show))
}
