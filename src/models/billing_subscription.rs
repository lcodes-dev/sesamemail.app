use laravel::auth::{Access, policy};
use laravel::model::{BelongsTo, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{Membership, Role, User, Workspace};

/// A failed payment keeps a workspace sending this long while the owner fixes it.
pub const GRACE: SignedDuration = SignedDuration::from_hours(7 * 24);

#[model]
pub struct BillingSubscription {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub plan: Plan,
    pub interval: Interval,
    /// A cheaper plan takes effect at once on Creem, but what was paid for lasts until the period ends.
    pub previous_plan: Option<Plan>,
    pub previous_plan_until: Option<Timestamp>,
    pub status: SubscriptionStatus,
    pub creem_subscription_id: Option<String>,
    pub creem_customer_id: Option<String>,
    pub product_id: String,
    pub current_period_start: Option<Timestamp>,
    pub current_period_end: Option<Timestamp>,
    pub past_due_since: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Plan {
    Send,
    SendInbox,
    SendMarketing,
    Engage,
}

impl Plan {
    pub const ALL: [Plan; 4] = [Plan::Send, Plan::SendInbox, Plan::SendMarketing, Plan::Engage];

    pub fn with(inbox: bool, marketing: bool) -> Plan {
        match (inbox, marketing) {
            (false, false) => Plan::Send,
            (true, false) => Plan::SendInbox,
            (false, true) => Plan::SendMarketing,
            (true, true) => Plan::Engage,
        }
    }

    pub fn includes(self, feature: Feature) -> bool {
        match feature {
            Feature::Mailboxes => matches!(self, Plan::SendInbox | Plan::Engage),
            Feature::Marketing => matches!(self, Plan::SendMarketing | Plan::Engage),
        }
    }

    /// In whole dollars; Creem's products carry the same prices.
    pub fn price(self, interval: Interval) -> i64 {
        let monthly = match self {
            Plan::Send => 5,
            Plan::SendInbox => 15,
            Plan::SendMarketing => 25,
            Plan::Engage => 30,
        };
        match interval {
            Interval::Monthly => monthly,
            Interval::Yearly => monthly * 10,
        }
    }

    pub fn yearly_cost(self, interval: Interval) -> i64 {
        match interval {
            Interval::Monthly => self.price(interval) * 12,
            Interval::Yearly => self.price(interval),
        }
    }
}

/// What the Inbox and Marketing add-ons unlock on top of Send.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Feature {
    Marketing,
    Mailboxes,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Interval {
    Monthly,
    Yearly,
}

/// Creem's subscription statuses, plus `disputed` once a payment is disputed.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SubscriptionStatus {
    Active,
    Trialing,
    PastDue,
    Unpaid,
    Paused,
    ScheduledCancel,
    Canceled,
    Expired,
    Disputed,
}

impl SubscriptionStatus {
    pub fn is_late(self) -> bool {
        matches!(self, Self::PastDue | Self::Unpaid)
    }
}

impl BillingSubscription {
    pub async fn of(workspace: &Workspace) -> laravel::Result<Option<Self>> {
        BillingSubscription::first_where(BillingSubscription::workspace_id.eq(workspace.id)).await
    }

    /// Whether the plan, or one it was downgraded from this period, includes the feature.
    pub fn includes(&self, feature: Feature) -> bool {
        let paid_for = self
            .previous_plan
            .zip(self.previous_plan_until)
            .is_some_and(|(plan, until)| plan.includes(feature) && laravel::now().timestamp() < until);

        self.allows_sending() && (self.plan.includes(feature) || paid_for)
    }

    /// The plan to record when it changes to `plan`: a feature given up stays until the paid period ends.
    pub fn keeps_until_period_end(&self, plan: Plan) -> (Option<Plan>, Option<Timestamp>) {
        let loses = [Feature::Marketing, Feature::Mailboxes]
            .into_iter()
            .any(|feature| self.includes(feature) && !plan.includes(feature));

        let now = laravel::now().timestamp();
        let still_paid = self.previous_plan_until.is_some_and(|until| now < until);

        match (loses, self.current_period_end) {
            (true, Some(end)) if still_paid => (self.previous_plan, Some(end)),
            (true, Some(end)) => (Some(self.plan), Some(end)),
            _ => (self.previous_plan, self.previous_plan_until),
        }
    }

    pub fn allows_sending(&self) -> bool {
        let now = laravel::now().timestamp();
        match self.status {
            SubscriptionStatus::Active | SubscriptionStatus::Trialing | SubscriptionStatus::ScheduledCancel => true,
            SubscriptionStatus::PastDue | SubscriptionStatus::Unpaid => {
                self.past_due_since.is_some_and(|since| now < since + GRACE)
            }
            SubscriptionStatus::Canceled => self.current_period_end.is_some_and(|end| now < end),
            SubscriptionStatus::Paused | SubscriptionStatus::Expired | SubscriptionStatus::Disputed => false,
        }
    }
}

pub struct BillingPolicy;

#[policy]
impl BillingPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner) => Access::allow(),
            Some(_) => Access::deny("Only the owner manages billing."),
            None => Access::deny_as_not_found(),
        })
    }
}
