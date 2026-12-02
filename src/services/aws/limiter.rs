use std::time::Duration;

use laravel::time::SignedDuration;
use laravel::{task, workflow};

use crate::models::{PolicyParameter, RateBucket};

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

/// Rather than hold a worker while the bucket refills, the step is retried later. Each retry counts against
/// the step's tries, so steps that call this need `THROTTLED_STEP_TRIES`.
pub async fn acquire_in_step(account_id: &str, region: &str) -> laravel::Result<()> {
    match acquire(account_id, region, STEP_WAIT).await {
        Err(error) if error.is::<Throttled>() => Err(workflow::retry_after(STEP_RETRY, error)),
        other => other,
    }
}

pub const THROTTLED_STEP_TRIES: u32 = 60;

const STEP_WAIT: Duration = Duration::from_millis(1500);
const STEP_RETRY: SignedDuration = SignedDuration::from_secs(5);
