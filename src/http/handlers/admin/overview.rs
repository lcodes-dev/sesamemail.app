use laravel::container::Inject;
use laravel::inertia::{self, Page, props};
use laravel::time::SignedDuration;

use crate::ingest;
use crate::models::{EmailEvent, Workspace};
use crate::services::aws::EventQueue;

/// Sending across every workspace, and what needs a platform admin: noisy workspaces and ingest.
pub async fn show(queue: Inject<dyn EventQueue>) -> laravel::Result<Page> {
    let hour_ago = laravel::now().timestamp() - SignedDuration::from_hours(1);

    Ok(inertia::render(
        "admin/Overview",
        props! {
            stats => EmailEvent::stats(None).await?,
            workspaces => Workspace::traffic().await?,
            ingest => ingest::health(&*queue).await?,
            events_last_hour => EmailEvent::query().filter(EmailEvent::received_at.gt(hour_ago)).count().await?,
        },
    ))
}
