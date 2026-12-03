use laravel::prelude::*;
use serde::Serialize;

use crate::http::handlers::api::require;
use crate::models::{ApiKey, Message, MessageState, Scope};

#[laravel::query]
#[derive(Serialize)]
pub struct Filters {
    state: Option<MessageState>,
}

pub async fn index(
    Authenticated(key): Authenticated<ApiKey>,
    Query(filters): Query<Filters>,
) -> laravel::Result<Response> {
    require(&key, Scope::Read)?;

    let messages = Message::query()
        .filter(Message::workspace_id.eq(key.workspace_id))
        .filter(filters.state.map(|state| Message::state.eq(state)))
        .order_by(Message::created_at.desc())
        .order_by(Message::id.desc())
        .cursor_paginate(50)
        .await?
        .appends(&filters);

    Ok(Json(messages).into_response())
}

pub async fn show(Authenticated(key): Authenticated<ApiKey>, message: Message) -> laravel::Result<Json<Message>> {
    require(&key, Scope::Read)?;
    if message.workspace_id != key.workspace_id {
        return Err(laravel::abort(404));
    }

    Ok(Json(message))
}
