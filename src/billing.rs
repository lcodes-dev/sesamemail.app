use hmac::{Hmac, KeyInit, Mac};
use laravel::db;
use laravel::http::client::{self, PendingRequest};
use laravel::mail;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str;
use laravel::time::{SignedDuration, Timestamp};
use serde::Serialize;
use serde_json::{Value, json};
use sha2::Sha256;

use crate::config::Creem;
use crate::http::handlers::dashboard;
use crate::mail::TrialEnding;
use crate::models::{
    BillingSubscription, Feature, Interval, Membership, MembershipStatus, Plan, Role, SubscriptionStatus, User,
    Workspace,
};

/// What Overview and Settings show about the workspace's plan.
#[derive(Serialize)]
pub struct Summary {
    subscription: Option<BillingSubscription>,
    trial: Option<Trial>,
    subscribed: bool,
    can_send: bool,
}

/// The workspace's free trial, until it first subscribes.
#[derive(Serialize)]
pub struct Trial {
    ends_at: Timestamp,
    days_left: i64,
    ended: bool,
}

pub const TRIAL_DAYS: i64 = 7;

pub fn config() -> Creem {
    laravel::config().section::<Creem>().clone()
}

pub fn enabled() -> bool {
    config().enabled()
}

pub const MARKETING_REQUIRED: &str = "Campaigns need the Marketing add-on. Its owner can add it in Settings.";

pub const REQUIRED: &str = "This workspace needs an active subscription to send. Its owner can set one up in Settings.";

pub async fn can_send(workspace: &Workspace) -> laravel::Result<bool> {
    if !enabled() || in_trial(workspace) {
        return Ok(true);
    }

    Ok(BillingSubscription::of(workspace)
        .await?
        .is_some_and(|subscription| subscription.allows_sending()))
}

/// Whether the workspace may use an add-on's feature: always during the trial, and when billing is off.
pub async fn has(workspace: &Workspace, feature: Feature) -> laravel::Result<bool> {
    if !enabled() || in_trial(workspace) {
        return Ok(true);
    }

    Ok(BillingSubscription::of(workspace)
        .await?
        .is_some_and(|subscription| subscription.includes(feature)))
}

/// The add-ons' features the workspace may not use.
pub async fn locked(workspace: &Workspace) -> laravel::Result<Vec<Feature>> {
    if !enabled() || in_trial(workspace) {
        return Ok(Vec::new());
    }
    let subscription = BillingSubscription::of(workspace).await?;

    Ok([Feature::Marketing, Feature::Mailboxes]
        .into_iter()
        .filter(|&feature| !subscription.as_ref().is_some_and(|s| s.includes(feature)))
        .collect())
}

pub fn in_trial(workspace: &Workspace) -> bool {
    workspace
        .trial_ends_at
        .is_some_and(|ends_at| laravel::now().timestamp() < ends_at)
}

pub async fn summary(workspace: &Workspace) -> laravel::Result<Option<Summary>> {
    if !enabled() {
        return Ok(None);
    }
    let subscription = BillingSubscription::of(workspace).await?;
    let subscribed = subscription.as_ref().is_some_and(BillingSubscription::allows_sending);
    let trial = match (&subscription, workspace.trial_ends_at) {
        (None, Some(ends_at)) => Some(Trial::ending(ends_at)),
        _ => None,
    };

    Ok(Some(Summary {
        can_send: subscribed || in_trial(workspace),
        subscription,
        trial,
        subscribed,
    }))
}

impl Trial {
    fn ending(ends_at: Timestamp) -> Trial {
        let left = (ends_at - laravel::now().timestamp()).as_secs();
        let day = 24 * 60 * 60;

        Trial {
            ends_at,
            days_left: ((left + day / 2) / day).clamp(0, TRIAL_DAYS),
            ended: left <= 0,
        }
    }
}

/// Starts a Creem checkout for the plan and returns where to send the owner.
pub async fn checkout(
    workspace: &Workspace,
    owner: &User,
    plan: Plan,
    interval: Interval,
    success_url: &str,
) -> laravel::Result<String> {
    let response: Value = creem()?
        .post("/v1/checkouts")
        .json(json!({
            "product_id": product(plan, interval)?,
            "request_id": str::uuid7(),
            "customer": { "email": owner.email },
            "success_url": success_url,
            "metadata": { "workspace_id": workspace.id },
        }))
        .await?
        .json()?;

    url(&response, "checkout_url")
}

/// Moves the subscription to another plan or interval: a dearer one is charged now, prorated, and a cheaper one
/// from the next charge.
pub async fn change_plan(
    subscription: &mut BillingSubscription,
    plan: Plan,
    interval: Interval,
) -> laravel::Result<()> {
    let Some(creem_id) = subscription.creem_subscription_id.clone() else {
        return Err(laravel::Error::msg("the subscription isn't on Creem"));
    };
    let product_id = product(plan, interval)?;
    let behavior = if plan.yearly_cost(interval) > subscription.plan.yearly_cost(subscription.interval) {
        "proration-charge-immediately"
    } else {
        "proration-none"
    };

    creem()?
        .post(format!("/v1/subscriptions/{creem_id}/upgrade"))
        .json(json!({ "product_id": product_id, "update_behavior": behavior }))
        .await?;

    let (previous_plan, previous_plan_until) = subscription.keeps_until_period_end(plan);
    update!(subscription {
        plan: plan,
        interval: interval,
        product_id: product_id,
        previous_plan: previous_plan,
        previous_plan_until: previous_plan_until,
    })
    .await
    .map(drop)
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

/// Emails each owner once, two days before the trial ends, while the workspace has no plan.
pub async fn remind_trials() -> laravel::Result<()> {
    if !enabled() {
        return Ok(());
    }
    let now = laravel::now().timestamp();
    let workspaces = Workspace::query()
        .filter(
            Workspace::trial_reminded_at.is_null()
                & Workspace::trial_ends_at.gt(now)
                & Workspace::trial_ends_at.le(now + REMINDER),
        )
        .get()
        .await?;

    for mut workspace in workspaces {
        if BillingSubscription::of(&workspace)
            .await?
            .is_some_and(|subscription| subscription.allows_sending())
        {
            continue;
        }
        let owners = Membership::query()
            .filter(
                Membership::workspace_id.eq(workspace.id)
                    & Membership::role.eq(Role::Owner)
                    & Membership::status.eq(MembershipStatus::Active),
            )
            .get()
            .await?;
        for owner in owners {
            let Some(owner) = User::find(owner.user_id).await? else {
                continue;
            };
            mail::to(&owner)
                .queue(TrialEnding {
                    workspace: workspace.name.clone(),
                    url: route!(dashboard::show, &workspace)?,
                })
                .await?;
        }
        update!(workspace {
            trial_reminded_at: Some(now)
        })
        .await?;
    }

    Ok(())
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

const REMINDER: SignedDuration = SignedDuration::from_hours(48);

fn product(plan: Plan, interval: Interval) -> laravel::Result<String> {
    let name = format!("{}_{}", enum_name(plan), enum_name(interval));

    config()
        .products
        .split(',')
        .filter_map(|entry| entry.trim().split_once('='))
        .find(|(key, _)| *key == name)
        .map(|(_, id)| id.to_owned())
        .ok_or_else(|| laravel::Error::msg(format!("CREEM_PRODUCTS has no {name}")))
}

fn plan_of(product_id: &str) -> Option<(Plan, Interval)> {
    Plan::ALL
        .into_iter()
        .flat_map(|plan| [(plan, Interval::Monthly), (plan, Interval::Yearly)])
        .find(|&(plan, interval)| product(plan, interval).is_ok_and(|id| id == product_id))
}

fn enum_name(value: impl Serialize) -> String {
    serde_json::to_value(value)
        .ok()
        .and_then(|value| value.as_str().map(str::to_owned))
        .unwrap_or_default()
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
    let Some((plan, interval)) = plan_of(&product_id) else {
        return Ok(());
    };
    let customer_id = subscription["customer"]["id"]
        .as_str()
        .or(subscription["customer"].as_str())
        .map(str::to_owned);
    let period_start = timestamp(&subscription["current_period_start_date"]);
    let period_end = timestamp(&subscription["current_period_end_date"]);

    match current {
        Some(mut current) => {
            let (previous_plan, previous_plan_until) = current.keeps_until_period_end(plan);
            update!(current {
                previous_plan: previous_plan,
                previous_plan_until: previous_plan_until,
                plan: plan,
                interval: interval,
                status: status,
                creem_subscription_id: Some(creem_id.to_owned()),
                creem_customer_id: customer_id.or(current.creem_customer_id.clone()),
                product_id: product_id,
                current_period_start: period_start.or(current.current_period_start),
                current_period_end: period_end.or(current.current_period_end),
                past_due_since: past_due_since,
            })
            .await
            .map(drop)
        }
        None => create!(BillingSubscription {
            workspace_id: workspace.id,
            plan: plan,
            interval: interval,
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
