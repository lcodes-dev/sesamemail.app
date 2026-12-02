mod connect_aws;
mod provision_workspace_region;
mod wire_region;

pub use connect_aws::{AccountTaken, ConnectAws};
pub use provision_workspace_region::ProvisionWorkspaceRegion;
pub use wire_region::WireRegion;

fn failure_message(error: &laravel::Error) -> String {
    match error.downcast_ref::<laravel::workflow::StepFailed>() {
        Some(failed) => failed.error().to_owned(),
        None => error.to_string(),
    }
}
