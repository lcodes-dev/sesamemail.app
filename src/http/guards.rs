use laravel::auth::RequestGuard;
use laravel::container::singleton;
use laravel::model::update;
use laravel::prelude::*;

use crate::models::ApiKey;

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
        update!(key {
            last_used_at: Some(laravel::now())
        })
        .await?;

        Ok(Some(key))
    }
}
