mod cors;
mod database;
pub mod services;
mod sesame;

pub use sesame::{AwsDriver, Sesame};

pub fn saas_enabled() -> bool {
    #[cfg(feature = "saas")]
    return laravel::config().section::<saas::SaasConfig>().enabled;

    #[cfg(not(feature = "saas"))]
    false
}
