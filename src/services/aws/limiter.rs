use std::time::Duration;

use laravel::task;

use crate::models::{PolicyParameter, RateBucket};
use crate::services::aws::Target;

/// Keyed by connection rather than account: an account has at most one connection, so it's the same bucket,
/// and a connection is known before its account is.
pub async fn control_plane(target: &Target) -> laravel::Result<()> {
    acquire(&target.connection.to_string(), &target.region, WAIT).await
}

pub async fn acquire(scope: &str, region: &str, wait: Duration) -> laravel::Result<()> {
    let rate: f64 = PolicyParameter::current("aws.control_plane_rps").await?;
    let key = format!("ses_api:{scope}:{region}");

    if !(rate.is_finite() && rate > 0.0) {
        return Err(Throttled { key }.into());
    }
    let bucket = RateBucket {
        key: &key,
        rate,
        burst: 1.0,
    };
    let started = std::time::Instant::now();

    loop {
        if bucket.take().await? {
            return Ok(());
        }
        if started.elapsed() >= wait {
            return Err(Throttled { key }.into());
        }

        task::sleep(Duration::from_secs_f64(1.0 / rate).min(wait.saturating_sub(started.elapsed()))).await;
    }
}

#[derive(Debug, thiserror::Error)]
#[error("no SES control-plane token for `{key}` became free in time")]
pub struct Throttled {
    pub key: String,
}

const WAIT: Duration = Duration::from_millis(1500);
