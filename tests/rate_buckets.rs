use std::time::Duration;

use app::models::{PolicyParameter, RateBucket};
use app::services::aws::limiter::{self, Throttled};
use laravel::Application;
use laravel::model::update;
use laravel::task;
use laravel::testing::prelude::*;

#[laravel::test]
async fn a_bucket_refills_at_its_rate(app: Application) -> laravel::Result<()> {
    let bucket = RateBucket {
        key: "test",
        rate: 0.8,
        burst: 1.0,
    };

    assert!(bucket.take().await?);
    assert!(!bucket.take().await?);

    app.travel(1.seconds());
    assert!(!bucket.take().await?);

    app.travel(300.milliseconds());
    assert!(bucket.take().await?);

    Ok(())
}

#[laravel::test]
async fn concurrent_callers_never_overdraw(_app: Application) -> laravel::Result<()> {
    let taken = task::map(0..6, 6, async |_| {
        RateBucket {
            key: "burst",
            rate: 1.0,
            burst: 3.0,
        }
        .take()
        .await
    })
    .await?;

    assert_eq!(taken.into_iter().filter(|taken| *taken).count(), 3);

    Ok(())
}

#[laravel::test]
async fn the_ses_limiter_gives_up_after_its_wait(_app: Application) -> laravel::Result<()> {
    limiter::acquire("123456789012", "eu-west-1", Duration::ZERO).await?;

    let error = limiter::acquire("123456789012", "eu-west-1", Duration::ZERO)
        .await
        .unwrap_err();
    assert!(error.is::<Throttled>());

    limiter::acquire("123456789012", "us-east-1", Duration::ZERO).await?;

    Ok(())
}

#[laravel::test]
async fn the_ses_limiter_waits_for_the_next_token(_app: Application) -> laravel::Result<()> {
    limiter::acquire("123456789012", "eu-west-1", Duration::ZERO).await?;

    limiter::acquire("123456789012", "eu-west-1", Duration::from_secs(3)).await?;

    Ok(())
}

#[laravel::test]
async fn a_zero_rate_refuses_instead_of_waiting_forever(_app: Application) -> laravel::Result<()> {
    let mut rate = PolicyParameter::find_or_fail("aws.control_plane_rps").await?;
    update!(rate { value: json!(0) }).await?;

    let error = limiter::acquire("123456789012", "eu-west-1", Duration::from_secs(5))
        .await
        .unwrap_err();
    assert!(error.is::<Throttled>());

    Ok(())
}
