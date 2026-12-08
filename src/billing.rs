use hmac::{Hmac, KeyInit, Mac};
use laravel::db;
use laravel::http::client::{self, PendingRequest};
use laravel::model::{create, update};
use laravel::str;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};
use sha2::Sha256;

use crate::config::Creem;
use crate::models::{BillingSubscription, Plan, SubscriptionStatus, User, Workspace};

/// What the owner sees on the Billing card, and what Overview flags.
#[derive(Serialize)]
pub struct Summary {
    plan: Plan,
    subscription: Option<BillingSubscription>,
    can_send: bool,
}

pub fn config() -> Creem {
    laravel::config().section::<Creem>().clone()
}

pub fn enabled() -> bool {
    config().enabled()
}

pub const REQUIRED: &str = "This workspace needs an active subscription to send. Its owner can set one up in Settings.";

pub async fn can_send(workspace: &Workspace) -> laravel::Result<bool> {
    if !enabled() {
        return Ok(true);
    }

    Ok(BillingSubscription::of(workspace)
        .await?
        .is_some_and(|subscription| subscription.allows_sending()))
}

pub async fn summary(workspace: &Workspace) -> laravel::Result<Option<Summary>> {
    if !enabled() {
        return Ok(None);
    }
    let subscription = BillingSubscription::of(workspace).await?;

    Ok(Some(Summary {
        plan: Plan::OwnAws,
        can_send: subscription.as_ref().is_some_and(BillingSubscription::allows_sending),
        subscription,
    }))
}

/// Starts a Creem checkout for the workspace's plan and returns where to send its owner.
pub async fn checkout(workspace: &Workspace, owner: &User, success_url: &str) -> laravel::Result<String> {
    let response: Value = creem()?
        .post("/v1/checkouts")
        .json(json!({
            "product_id": product()?,
            "request_id": str::uuid7(),
            "customer": { "email": owner.email },
            "success_url": success_url,
            "metadata": { "workspace_id": workspace.id },
        }))
        .await?
        .json()?;

    url(&response, "checkout_url")
}

/// A link into Creem's customer portal, where the owner changes card, cancels or downloads invoices.
pub async fn portal(customer_id: &str) -> laravel::Result<String> {
    let response: Value = creem()?
        .post("/v1/customers/billing")
        .json(json!({ "customer_id": customer_id }))
        .await?
        .json()?;

    url(&response, "customer_portal_link")
}

/// Whether `signature` is Creem's HMAC-SHA256 of the raw body under the webhook secret, compared in constant time.
pub fn verify(body: &[u8], signature: &str) -> bool {
    let (Some(secret), Ok(signature)) = (config().webhook_secret, hex::decode(signature)) else {
        return false;
    };
    let mut mac = Hmac::<Sha256>::new_from_slice(secret.as_bytes()).expect("HMAC takes keys of any length");
    mac.update(body);

    mac.verify_slice(&signature).is_ok()
}

/// Applies one Creem webhook event, once: a redelivery with the same id changes nothing.
pub async fn handle(event: &Value) -> laravel::Result<()> {
    let (Some(id), Some(kind)) = (event["id"].as_str(), event["eventType"].as_str()) else {
        return Ok(());
    };
    let object = &event["object"];

    db::transaction(async |_| {
        let fresh = db::query!(
            "INSERT INTO billing_events (id, event_type, received_at) VALUES ({id}, {kind}, NOW())
             ON CONFLICT (id) DO NOTHING RETURNING id"
        )
        .scalar::<String>()
        .await?;
        if fresh.is_none() {
            return Ok(());
        }

        match kind {
            "checkout.completed" => sync(&object["subscription"], &object["metadata"]).await,
            "dispute.created" => dispute(&object["subscription"]).await,
            kind if kind.starts_with("subscription.") => sync(object, &object["metadata"]).await,
            _ => Ok(()),
        }
    })
    .await
}

fn product() -> laravel::Result<String> {
    config()
        .own_aws_product
        .ok_or_else(|| laravel::Error::msg("set CREEM_PRODUCT_OWN_AWS to sell the plan"))
}

fn creem() -> laravel::Result<PendingRequest> {
    let config = config();
    let key = config
        .api_key
        .clone()
        .ok_or_else(|| laravel::Error::msg("set CREEM_API_KEY to use Creem billing"))?;

    Ok(client::base_url(config.base_url())
        .header("x-api-key", key)
        .accept_json()
        .ensure_successful())
}

fn url(response: &Value, field: &str) -> laravel::Result<String> {
    response[field]
        .as_str()
        .map(str::to_owned)
        .ok_or_else(|| laravel::Error::msg(format!("Creem's answer had no {field}")))
}

/// Brings the workspace's subscription row in line with a Creem subscription object.
async fn sync(subscription: &Value, metadata: &Value) -> laravel::Result<()> {
    let Some(creem_id) = subscription["id"].as_str() else {
        return Ok(());
    };
    let Ok(status) = serde_json::from_value::<SubscriptionStatus>(subscription["status"].clone()) else {
        return Ok(());
    };
    let existing = BillingSubscription::first_where(BillingSubscription::creem_subscription_id.eq(creem_id)).await?;
    let workspace_id = match (&existing, metadata["workspace_id"].as_str()) {
        (Some(existing), _) => existing.workspace_id,
        (None, Some(id)) => id.parse()?,
        (None, None) => return Ok(()),
    };
    let Some(workspace) = Workspace::find(workspace_id).await? else {
        return Ok(());
    };
    let current = BillingSubscription::of(&workspace).await?;
    let past_due_since = match (status.is_late(), &current) {
        (false, _) => None,
        (true, Some(current)) if current.past_due_since.is_some() => current.past_due_since,
        (true, _) => Some(laravel::now().timestamp()),
    };
    let product_id = subscription["product"]["id"]
        .as_str()
        .or(subscription["product"].as_str())
        .map(str::to_owned)
        .or_else(|| current.as_ref().map(|current| current.product_id.clone()))
        .unwrap_or_default();
    let customer_id = subscription["customer"]["id"]
        .as_str()
        .or(subscription["customer"].as_str())
        .map(str::to_owned);
    let period_start = timestamp(&subscription["current_period_start_date"]);
    let period_end = timestamp(&subscription["current_period_end_date"]);
    let plan = Plan::OwnAws;

    match current {
        Some(mut current) => update!(current {
            plan: plan,
            status: status,
            creem_subscription_id: Some(creem_id.to_owned()),
            creem_customer_id: customer_id.or(current.creem_customer_id.clone()),
            product_id: product_id,
            current_period_start: period_start.or(current.current_period_start),
            current_period_end: period_end.or(current.current_period_end),
            past_due_since: past_due_since,
        })
        .await
        .map(drop),
        None => create!(BillingSubscription {
            workspace_id: workspace.id,
            plan: plan,
            status: status,
            creem_subscription_id: Some(creem_id.to_owned()),
            creem_customer_id: customer_id,
            product_id: product_id,
            current_period_start: period_start,
            current_period_end: period_end,
            past_due_since: past_due_since,
        })
        .await
        .map(drop),
    }
}

async fn dispute(subscription: &Value) -> laravel::Result<()> {
    let Some(creem_id) = subscription["id"].as_str().or(subscription.as_str()) else {
        return Ok(());
    };
    let Some(mut subscription) =
        BillingSubscription::first_where(BillingSubscription::creem_subscription_id.eq(creem_id)).await?
    else {
        return Ok(());
    };

    update!(subscription {
        status: SubscriptionStatus::Disputed
    })
    .await
    .map(drop)
}

fn timestamp(value: &Value) -> Option<Timestamp> {
    value.as_str()?.parse().ok()
}
