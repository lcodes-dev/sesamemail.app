use laravel::model::update;
use laravel::queue::{Queueable, job};
use laravel::str::Uuid;

use crate::models::{DeliveryStatus, WebhookDelivery};
use crate::webhooks;

#[derive(Queueable)]
pub struct DeliverWebhook {
    pub delivery_id: Uuid,
}

#[job(tries = 6, backoff = [1.minutes(), 5.minutes(), 30.minutes(), 2.hours(), 6.hours()])]
impl DeliverWebhook {
    async fn handle(self) -> laravel::Result<()> {
        match WebhookDelivery::find(self.delivery_id).await? {
            Some(delivery) if delivery.status == DeliveryStatus::Pending => webhooks::deliver(delivery).await,
            _ => Ok(()),
        }
    }

    async fn failed(self, _: &laravel::Error) -> laravel::Result<()> {
        let Some(mut delivery) = WebhookDelivery::find(self.delivery_id).await? else {
            return Ok(());
        };

        update!(delivery {
            status: DeliveryStatus::Failed
        })
        .await
        .map(drop)
    }
}
