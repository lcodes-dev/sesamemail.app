mod cors;
mod database;
pub mod services;
mod sesame;

pub use sesame::{AwsDriver, Sesame};

pub fn saas_enabled() -> bool {
    laravel::config().section::<Sesame>().saas_enabled
}
