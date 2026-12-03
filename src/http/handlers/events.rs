use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde::Serialize;

use crate::models::{EmailEvent, EventType, Workspace};

#[laravel::query]
#[derive(Serialize)]
pub struct Filters {
    event_type: Option<EventType>,
    #[validate(max_length(254))]
    recipient: Option<String>,
}

pub async fn index(workspace: Workspace, Query(filters): Query<Filters>) -> laravel::Result<Page> {
    let counts = counts(&workspace, filters.recipient.as_deref()).await?;
    let workspace_id = workspace.id;

    Ok(inertia::render(
        "events/Index",
        props! {
            events => inertia::scroll_with(async move || {
                EmailEvent::query()
                    .filter(EmailEvent::workspace_id.eq(workspace_id))
                    .filter(filters.event_type.map(|event_type| EmailEvent::event_type.eq(event_type)))
                    .filter(filters.recipient.as_ref().map(|recipient| EmailEvent::recipient.eq(recipient.to_lowercase())))
                    .order_by(EmailEvent::occurred_at.desc())
                    .order_by(EmailEvent::id.desc())
                    .cursor_paginate(50)
                    .await
                    .map(|page| page.appends(&filters))
            }),
            counts,
        },
    ))
}

#[derive(Serialize, db::FromRow)]
struct Count {
    event_type: String,
    count: i64,
}

async fn counts(workspace: &Workspace, recipient: Option<&str>) -> laravel::Result<Vec<Count>> {
    let (workspace_id, recipient) = (workspace.id, recipient.map(str::to_lowercase));

    db::query!(
        "SELECT event_type, COUNT(*) AS count FROM email_events
         WHERE workspace_id = {workspace_id} AND ({recipient}::text IS NULL OR recipient = {recipient})
         GROUP BY event_type ORDER BY count DESC"
    )
    .select_as::<Count>()
    .await
}
