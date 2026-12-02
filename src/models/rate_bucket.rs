use laravel::db;
use laravel::time::Timestamp;

pub struct RateBucket<'a> {
    pub key: &'a str,
    pub rate: f64,
    pub burst: f64,
}

impl RateBucket<'_> {
    /// One statement, so concurrent callers can't overdraw the bucket...
    pub async fn take(&self) -> laravel::Result<bool> {
        let (key, rate, burst) = (self.key, self.rate, self.burst);
        let now: Timestamp = laravel::now().into();
        let full = burst - 1.0;

        let taken = db::query!(
            "INSERT INTO rate_buckets (key, tokens, updated_at) VALUES ({key}, {full}, {now})
             ON CONFLICT (key) DO UPDATE
             SET tokens = LEAST({burst}, rate_buckets.tokens
                     + EXTRACT(EPOCH FROM ({now} - rate_buckets.updated_at)) * {rate}) - 1,
                 updated_at = {now}
             WHERE LEAST({burst}, rate_buckets.tokens
                     + EXTRACT(EPOCH FROM ({now} - rate_buckets.updated_at)) * {rate}) >= 1
             RETURNING tokens"
        )
        .select_one()
        .await?;

        Ok(taken.is_some())
    }
}
