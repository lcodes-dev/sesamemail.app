mod connect_aws;
mod provision_workspace_region;
mod request_production_access;
mod verify_identity;
mod wire_region;

pub use connect_aws::{AccountChanged, AccountTaken, ConnectAws};
pub use provision_workspace_region::ProvisionWorkspaceRegion;
pub use request_production_access::RequestProductionAccess;
pub use verify_identity::{VerifyIdentity, check_now};
pub use wire_region::WireRegion;

use laravel::time::SignedDuration;

const FIRST_WAIT: SignedDuration = SignedDuration::from_mins(1);
const LONGEST_WAIT: SignedDuration = SignedDuration::from_hours(1);

fn failure_message(error: &laravel::Error) -> String {
    match error.downcast_ref::<laravel::workflow::StepFailed>() {
        Some(failed) => failed.error().to_owned(),
        None => error.to_string(),
    }
}

fn backoff(attempt: i32) -> SignedDuration {
    (FIRST_WAIT * 2_i32.pow(attempt.clamp(0, 6) as u32)).min(LONGEST_WAIT)
}
