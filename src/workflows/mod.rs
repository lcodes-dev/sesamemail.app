mod connect_aws;
mod wire_region;

pub use connect_aws::{AccountTaken, ConnectAws};
pub use wire_region::WireRegion;

fn failure_message(error: &laravel::Error) -> String {
    match error.downcast_ref::<laravel::workflow::StepFailed>() {
        Some(failed) => failed.error().to_owned(),
        None => error.to_string(),
    }
}
