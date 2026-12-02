use laravel::model::model;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::de::DeserializeOwned;

use crate::config::saas_enabled;

#[model]
pub struct PolicyParameter {
    #[key]
    pub key: String,
    pub value: serde_json::Value,
    pub description: String,
    pub updated_at: Option<Timestamp>,
    pub updated_by: Option<Uuid>,
}

impl PolicyParameter {
    /// The current value of a policy parameter, read once per request or job.
    pub async fn current<T: DeserializeOwned>(key: &str) -> laravel::Result<T> {
        let stored = laravel::once_for(key.to_owned(), async |key| PolicyParameter::find(key).await).await?;

        let value = match stored {
            Some(parameter) => parameter.value,
            None => default(key).ok_or_else(|| laravel::Error::msg(format!("unknown policy parameter `{key}`")))?,
        };

        serde_json::from_value(value).map_err(|error| laravel::Error::msg(format!("policy parameter `{key}`: {error}")))
    }
}

/// Parameters whose default depends on how the install runs, so the migration can't seed them.
fn default(key: &str) -> Option<serde_json::Value> {
    match key {
        "webhooks.allow_private_targets" => Some(serde_json::Value::Bool(!saas_enabled())),
        _ => None,
    }
}
