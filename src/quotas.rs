use laravel::model::update;
use laravel::task;

use crate::models::{ConnectionRegion, RegionStatus};
use crate::services::aws::SesGateway;

/// Reads each region's sending quota back from SES, so what people see and the quota check before a send keep up
/// with what was sent. A region AWS moved out of the sandbox outside Sesame is marked as in production.
pub async fn refresh() -> laravel::Result<()> {
    let ses = laravel::resolve::<dyn SesGateway>().await?;
    let regions = ConnectionRegion::query()
        .filter(ConnectionRegion::archived_at.is_null())
        .get()
        .await?;

    task::map(regions, 8, async |region| {
        if let Err(error) = refresh_region(&*ses, region).await {
            tracing::warn!(%error, "couldn't refresh a region's sending quota");
        }
        Ok::<_, laravel::Error>(())
    })
    .await?;

    Ok(())
}

async fn refresh_region(ses: &dyn SesGateway, mut region: ConnectionRegion) -> laravel::Result<()> {
    let connection = region.aws_connection().first_or_fail().await?;
    let account = ses.account(&connection.target(&region.region)).await?;
    let status = if account.production_access {
        RegionStatus::Production
    } else {
        region.status
    };

    update!(region {
        status,
        sending_enabled: account.sending_enabled,
        enforcement_status: Some(account.enforcement_status),
        max_24h: account.max_24h,
        max_rate: account.max_rate,
        sent_24h: account.sent_24h,
        quota_checked_at: laravel::now(),
    })
    .await
}
