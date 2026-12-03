use laravel::prelude::*;
use serde_json::{Value, json};

use crate::http::handlers::api::require;
use crate::models::{ApiKey, Scope, Suppression, SuppressionReason};

#[laravel::input]
#[validate(anyone)]
pub struct SuppressAddress {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
}

pub async fn index(Authenticated(key): Authenticated<ApiKey>) -> laravel::Result<Response> {
    require(&key, Scope::Read)?;

    let suppressions = Suppression::query()
        .filter(Suppression::workspace_id.eq(key.workspace_id))
        .order_by(Suppression::created_at.desc())
        .order_by(Suppression::id.desc())
        .cursor_paginate(100)
        .await?;

    Ok(Json(suppressions).into_response())
}

pub async fn store(
    Authenticated(key): Authenticated<ApiKey>,
    Valid(form): Valid<SuppressAddress>,
) -> laravel::Result<Json<Value>> {
    require(&key, Scope::Full)?;

    Suppression::add(key.workspace_id, &form.email, SuppressionReason::Manual, "api", None).await?;

    Ok(Json(json!({ "email": form.email })))
}

pub async fn destroy(
    Authenticated(key): Authenticated<ApiKey>,
    Params(email): Params<String>,
) -> laravel::Result<StatusCode> {
    require(&key, Scope::Full)?;

    Suppression::query()
        .filter(Suppression::workspace_id.eq(key.workspace_id) & Suppression::email.eq(email.to_lowercase()))
        .delete()
        .await?;

    Ok(StatusCode::NO_CONTENT)
}
