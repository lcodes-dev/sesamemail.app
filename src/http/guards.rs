use laravel::auth::RequestGuard;
use laravel::container::singleton;
use laravel::model::update;
use laravel::prelude::*;
use laravel::time::{SignedDuration, Timestamp};

use crate::models::{ApiKey, PersonalAccessToken};

/// Recording every request would add a write to each send; a minute is close enough for "last used".
const RECORD_USE_EVERY: SignedDuration = SignedDuration::from_mins(1);

#[singleton]
pub struct ApiKeys;

impl RequestGuard for ApiKeys {
    type User = ApiKey;

    async fn user(&self, request: &Request) -> laravel::Result<Option<ApiKey>> {
        let Some(token) = request.bearer_token() else {
            return Ok(None);
        };
        let Some(mut key) = ApiKey::active(token).await? else {
            return Ok(None);
        };
        if let Some(now) = due(key.last_used_at) {
            update!(key {
                last_used_at: Some(now)
            })
            .await?;
        }

        Ok(Some(key))
    }
}

#[singleton]
pub struct McpTokens;

impl RequestGuard for McpTokens {
    type User = PersonalAccessToken;

    async fn user(&self, request: &Request) -> laravel::Result<Option<PersonalAccessToken>> {
        let Some(plaintext) = request.bearer_token() else {
            return Ok(None);
        };
        let Some(mut token) = PersonalAccessToken::active(plaintext).await? else {
            return Ok(None);
        };
        if let Some(now) = due(token.last_used_at) {
            update!(token {
                last_used_at: Some(now)
            })
            .await?;
        }

        Ok(Some(token))
    }
}

/// The time to record as "last used", when the recorded one is old enough to replace.
fn due(last_used: Option<Timestamp>) -> Option<Timestamp> {
    let now = laravel::now().timestamp();

    last_used
        .is_none_or(|used| now.duration_since(used) >= RECORD_USE_EVERY)
        .then_some(now)
}
