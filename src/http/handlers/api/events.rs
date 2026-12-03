use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;

use crate::http::handlers::api::require;
use crate::models::{ApiKey, EmailEvent, EventType, Scope};

#[laravel::query]
#[derive(Serialize)]
pub struct Filters {
    #[serde(rename = "type")]
    event_type: Option<EventType>,
    #[validate(max_length(254))]
    recipient: Option<String>,
    message_id: Option<Uuid>,
    since: Option<Timestamp>,
}

pub async fn index(
    Authenticated(key): Authenticated<ApiKey>,
    Query(filters): Query<Filters>,
) -> laravel::Result<Response> {
    require(&key, Scope::Read)?;

    let events = EmailEvent::query()
        .filter(EmailEvent::workspace_id.eq(key.workspace_id))
        .filter(
            filters
                .event_type
                .map(|event_type| EmailEvent::event_type.eq(event_type)),
        )
        .filter(
            filters
                .recipient
                .as_ref()
                .map(|recipient| EmailEvent::recipient.eq(recipient.to_lowercase())),
        )
        .filter(
            filters
                .message_id
                .map(|message_id| EmailEvent::message_id.eq(message_id)),
        )
        .filter(filters.since.map(|since| EmailEvent::occurred_at.ge(since)))
        .order_by(EmailEvent::occurred_at.desc())
        .order_by(EmailEvent::id.desc())
        .cursor_paginate(100)
        .await?
        .appends(&filters);

    Ok(Json(events).into_response())
}
