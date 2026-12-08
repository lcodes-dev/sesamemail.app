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

    pub fn inbox(self) -> bool {
        matches!(self, Plan::SendInbox | Plan::Engage)
    }

    pub fn marketing(self) -> bool {
        matches!(self, Plan::SendMarketing | Plan::Engage)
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
