use async_trait::async_trait;
use laravel::str::Uuid;

use crate::{WorkspaceId, WorkspaceMode};

/// The id of the message or campaign recipient a reservation is for.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub struct LedgerRef(pub Uuid);

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Admit {
    Permit,
    Deny { code: &'static str, message: String },
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum BillingStatus {
    Active,
    Restricted { message: String },
    Suspended { message: String },
}

#[async_trait]
pub trait Billing: Send + Sync {
    /// Runs inside the admission transaction. Reserves or permits `n` sends for `reference`.
    async fn admit(&self, ws: WorkspaceId, mode: WorkspaceMode, reference: LedgerRef, n: u32)
    -> laravel::Result<Admit>;

    /// Returns a reservation for sends that never reached SES or were definitively rejected by it.
    async fn release(&self, ws: WorkspaceId, reference: LedgerRef, n: u32) -> laravel::Result<()>;

    /// Banner and gating state for the UI and campaign launch.
    async fn status(&self, ws: WorkspaceId) -> laravel::Result<BillingStatus>;
}

/// Billing for installs without the SaaS module: every send is permitted.
pub struct FreeBilling;

#[async_trait]
impl Billing for FreeBilling {
    async fn admit(&self, _: WorkspaceId, _: WorkspaceMode, _: LedgerRef, _: u32) -> laravel::Result<Admit> {
        Ok(Admit::Permit)
    }

    async fn release(&self, _: WorkspaceId, _: LedgerRef, _: u32) -> laravel::Result<()> {
        Ok(())
    }

    async fn status(&self, _: WorkspaceId) -> laravel::Result<BillingStatus> {
        Ok(BillingStatus::Active)
    }
}
