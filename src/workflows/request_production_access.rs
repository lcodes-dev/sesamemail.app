use laravel::container::Inject;
use laravel::model::update;
use laravel::queue::Queueable;
use laravel::str::Uuid;
use laravel::workflow::{Run, workflow};
use serde::{Deserialize, Serialize};

use crate::models::{AwsConnection, ConnectionRegion, RegionStatus};
use crate::services::aws::{ProductionAccessRequest, ReviewStatus, SesGateway, THROTTLED_STEP_TRIES, step_error};
use crate::workflows::backoff;

#[derive(Queueable)]
pub struct RequestProductionAccess {
    pub connection_region_id: Uuid,
    pub credential_version: i32,
    /// `None` only watches a review that's already open, such as one found by `aws.connect`.
    pub request: Option<ProductionAccessRequest>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
enum Review {
    Decided,
    Open,
}

#[workflow(name = "region.production_access")]
impl RequestProductionAccess {
    async fn handle(self, run: &Run, ses: Inject<dyn SesGateway>) -> laravel::Result<()> {
        run.step("request", self.request(&*ses))
            .tries(THROTTLED_STEP_TRIES)
            .await?;

        let mut attempt = 0;
        loop {
            run.sleep(backoff(attempt)).await?;

            let review = run
                .step(format!("check {attempt}"), self.check(&*ses))
                .tries(THROTTLED_STEP_TRIES)
                .await?;
            if review == Review::Decided {
                return Ok(());
            }
            attempt += 1;
        }
    }

    async fn failed(self, _: &laravel::Error) -> laravel::Result<()> {
        let Some(mut region) = ConnectionRegion::find(self.connection_region_id).await? else {
            return Ok(());
        };
        let connection = AwsConnection::find_or_fail(region.aws_connection_id).await?;
        if connection.credential_version != self.credential_version || region.status != RegionStatus::Review {
            return Ok(());
        }

        update!(region {
            status: RegionStatus::Sandbox,
            pa_review_status: Some(ReviewStatus::Failed),
        })
        .await
        .map(drop)
    }

    pub fn unique_key(&self) -> String {
        format!(
            "region.production_access.{}.v{}",
            self.connection_region_id, self.credential_version
        )
    }

    async fn request(&self, ses: &dyn SesGateway) -> laravel::Result<()> {
        let Some(request) = &self.request else {
            return Ok(());
        };
        let (region, connection) = self.load().await?;

        ses.request_production_access(&connection.target(&region.region), request)
            .await
            .map_err(step_error)
    }

    async fn check(&self, ses: &dyn SesGateway) -> laravel::Result<Review> {
        let (mut region, connection) = self.load().await?;
        let account = ses
            .account(&connection.target(&region.region))
            .await
            .map_err(step_error)?;
        let decided = account.production_access
            || account
                .review
                .as_ref()
                .is_some_and(|review| review.status != ReviewStatus::Pending);
        let status = if decided {
            RegionStatus::of(&account)
        } else {
            RegionStatus::Review
        };

        update!(region {
            status,
            pa_case_id: account.review.as_ref().map(|review| review.case_id.clone()),
            pa_review_status: account.review.as_ref().map(|review| review.status),
            max_24h: account.max_24h,
            max_rate: account.max_rate,
            sent_24h: account.sent_24h,
            quota_checked_at: laravel::now(),
        })
        .await?;

        Ok(if decided { Review::Decided } else { Review::Open })
    }

    async fn load(&self) -> laravel::Result<(ConnectionRegion, AwsConnection)> {
        let region = ConnectionRegion::find_or_fail(self.connection_region_id).await?;
        let connection = AwsConnection::current(region.aws_connection_id, self.credential_version).await?;

        Ok((region, connection))
    }
}
