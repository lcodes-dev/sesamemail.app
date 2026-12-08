use laravel::container::Inject;
use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::time::SignedDuration;
use serde::Serialize;

use crate::ingest;
use crate::models::{PlatformPolicy, User};
use crate::services::aws::EventQueue;

#[derive(Serialize, db::FromRow)]
struct DroppedEvents {
    reason: String,
    count: i64,
}

/// How SES events flow back from every connected region.
pub async fn show(Authenticated(user): Authenticated<User>, queue: Inject<dyn EventQueue>) -> laravel::Result<Page> {
    let since = laravel::time::today() - SignedDuration::from_hours(7 * 24);
    let drops =
        db::query!("SELECT reason, SUM(count)::bigint AS count FROM ingest_drops WHERE day >= {since} GROUP BY reason")
            .select_as::<DroppedEvents>()
            .await?;

    Ok(inertia::render(
        "admin/Ingest",
        props! {
            regions => ingest::health(&*queue).await?,
            drops,
            can_operate => user.can(PlatformPolicy::operate, ()).await?,
        },
    ))
}
