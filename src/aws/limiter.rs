use std::time::Duration;

use laravel::task;

use crate::models::{PolicyParameter, RateBucket};

/// SES allows one control-plane request a second per account and region, across every process.
///
/// Waits at most `wait`, so workflow steps can sleep and retry instead of holding a worker.
pub async fn acquire(account_id: &str, region: &str, wait: Duration) -> laravel::Result<()> {
    let rate: f64 = PolicyParameter::current("aws.control_plane_rps").await?;
    let key = format!("ses_api:{account_id}:{region}");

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
