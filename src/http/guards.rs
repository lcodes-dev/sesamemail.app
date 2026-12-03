use laravel::auth::RequestGuard;
use laravel::container::singleton;
use laravel::model::update;
use laravel::prelude::*;
use laravel::time::SignedDuration;

use crate::models::ApiKey;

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
        let now = laravel::now().timestamp();
        if key
            .last_used_at
            .is_none_or(|used| now.duration_since(used) >= RECORD_USE_EVERY)
        {
            update!(key {
                last_used_at: Some(now)
            })
            .await?;
        }

        Ok(Some(key))
    }
}
