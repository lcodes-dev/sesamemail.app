pub mod retries;
pub mod secret_rotations;
pub mod tests;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::time::SignedDuration;
use laravel::validation::invalid;

use crate::models::{
    DeliveryStatus, PolicyParameter, SendingPolicy, User, Webhook, WebhookDelivery, WebhookSecret, Workspace,
};

/// The events an endpoint can subscribe to: every SES event type, plus Sesame's own send outcomes.
pub const EVENT_TYPES: [&str; 12] = [
    "message.accepted",
    "message.rejected",
    "send",
    "delivery",
    "bounce",
    "complaint",
    "reject",
    "delivery_delay",
    "open",
    "click",
    "rendering_failure",
    "subscription",
];

#[laravel::input]
#[validate(authorize(SendingPolicy::manage, route("workspace")))]
pub struct SaveEndpoint {
    #[validate(required, url, max_length(2048))]
    url: String,
    #[validate(
        required,
        distinct,
        each(one_of(
            "message.accepted",
            "message.rejected",
            "send",
            "delivery",
            "bounce",
            "complaint",
            "reject",
            "delivery_delay",
            "open",
            "click",
            "rendering_failure",
            "subscription"
        ))
    )]
    event_types: Vec<String>,
    enabled: Option<bool>,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let endpoints = workspace.webhooks().order_by(Webhook::created_at.asc()).get().await?;
    let deliveries = WebhookDelivery::query()
        .filter(WebhookDelivery::workspace_id.eq(workspace.id))
        .order_by(WebhookDelivery::created_at.desc())
        .limit(20)
        .get()
        .await?;
    let secret = WebhookSecret::find(workspace.id).await?;

    Ok(inertia::render(
        "webhooks/Index",
        props! {
            endpoints,
            deliveries,
            success_rates => success_rates(&workspace).await?,
            has_secret => secret.is_some(),
            rotated_at => secret.and_then(|secret| secret.rotated_at),
            event_types => EVENT_TYPES,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(workspace: Workspace, Valid(form): Valid<SaveEndpoint>) -> laravel::Result<Redirect> {
    check_url(&form.url).await?;

    create!(Webhook {
        workspace_id: workspace.id,
        url: form.url,
        event_types: db::Json(form.event_types),
        enabled: form.enabled.unwrap_or(true),
    })
    .await?;
    inertia::flash("toast", "Endpoint added.")?;

    Ok(redirect!(index, &workspace))
}

pub async fn update(
    workspace: Workspace,
    mut webhook: Webhook,
    Valid(form): Valid<SaveEndpoint>,
) -> laravel::Result<Redirect> {
    check_url(&form.url).await?;

    update!(webhook {
        url: form.url,
        event_types: db::Json(form.event_types),
        enabled: form.enabled.unwrap_or(webhook.enabled),
    })
    .await?;

    Ok(redirect!(index, &workspace))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    webhook: Webhook,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    webhook.delete().await?;
    inertia::flash("toast", "Endpoint deleted.")?;

    Ok(redirect!(index, &workspace))
}

/// Plain http is only for trying webhooks against a local server, where private targets are allowed.
async fn check_url(url: &str) -> laravel::Result<()> {
    let allow_private: bool = PolicyParameter::current("webhooks.allow_private_targets").await?;
    let local = ["http://localhost", "http://127.0.0.1"]
        .iter()
        .any(|prefix| url.starts_with(prefix));

    if url.starts_with("https://") || (allow_private && local) {
        Ok(())
    } else {
        invalid!(url => "Use an https:// address.");
    }
}

#[derive(serde::Serialize, db::FromRow)]
struct SuccessRate {
    endpoint_id: laravel::str::Uuid,
    delivered: i64,
    total: i64,
}

async fn success_rates(workspace: &Workspace) -> laravel::Result<Vec<SuccessRate>> {
    let (workspace_id, since) = (
        workspace.id,
        laravel::now().timestamp() - SignedDuration::from_hours(7 * 24),
    );
    let delivered = DeliveryStatus::Delivered;

    db::query!(
        "SELECT endpoint_id, COUNT(*) FILTER (WHERE status = {delivered}) AS delivered, COUNT(*) AS total
         FROM webhook_deliveries WHERE workspace_id = {workspace_id} AND created_at >= {since}
         GROUP BY endpoint_id"
    )
    .select_as::<SuccessRate>()
    .await
}
