use std::sync::Arc;

use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use laravel::prelude::*;
use laravel::str::Uuid;
use serde::{Deserialize, Serialize};

mod billing;

pub use billing::{Admit, Billing, BillingStatus, FreeBilling, LedgerRef};

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
pub struct WorkspaceId(pub Uuid);

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum WorkspaceMode {
    Byo,
    Tenant,
}

/// Binds the core implementations of every contract.
///
/// Add it before any provider that replaces one of them, such as the SaaS provider.
pub struct Defaults;

impl ServiceProvider for Defaults {
    fn register(&self, app: &mut Registrar) {
        app.singleton_as(async |_| Ok(Arc::new(FreeBilling) as Arc<dyn Billing>));
    }
}
