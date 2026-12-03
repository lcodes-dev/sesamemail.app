use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::webhooks;
use crate::jobs::DeliverWebhook;
use crate::models::{DeliveryStatus, SendingPolicy, User, Webhook, WebhookDelivery, Workspace};

/// Sends an endpoint's failed deliveries again now, instead of waiting for the next automatic try.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    webhook: Webhook,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    let failed = webhook
        .deliveries()
        .filter(WebhookDelivery::status.ne(DeliveryStatus::Delivered))
        .get()
        .await?;
    for mut delivery in failed {
        update!(delivery {
            status: DeliveryStatus::Pending
        })
        .await?;
        DeliverWebhook {
            delivery_id: delivery.id,
        }
        .dispatch()
        .await?;
    }
    inertia::flash("toast", "Retrying failed deliveries.")?;

    Ok(redirect!(webhooks::index, &workspace))
}
