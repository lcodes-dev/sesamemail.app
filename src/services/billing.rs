use async_trait::async_trait;
use laravel::container::singleton;
use laravel::str::Uuid;

use crate::models::Workspace;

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
    /// Runs inside the admission transaction...
    async fn admit(&self, workspace: &Workspace, reference: Uuid, sends: u32) -> laravel::Result<Admit>;

    async fn release(&self, workspace: &Workspace, reference: Uuid, sends: u32) -> laravel::Result<()>;

    async fn status(&self, workspace: &Workspace) -> laravel::Result<BillingStatus>;
}

pub struct FreeBilling;

#[async_trait]
impl Billing for FreeBilling {
    async fn admit(&self, _: &Workspace, _: Uuid, _: u32) -> laravel::Result<Admit> {
        Ok(Admit::Permit)
    }

    async fn release(&self, _: &Workspace, _: Uuid, _: u32) -> laravel::Result<()> {
        Ok(())
    }

    async fn status(&self, _: &Workspace) -> laravel::Result<BillingStatus> {
        Ok(BillingStatus::Active)
    }
}

#[singleton(as = dyn Billing)]
async fn billing() -> laravel::Result<FreeBilling> {
    Ok(FreeBilling)
}
