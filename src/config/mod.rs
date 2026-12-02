mod cors;
mod database;
pub mod services;

pub fn saas_enabled() -> bool {
    #[cfg(feature = "saas")]
    return laravel::config().section::<saas::SaasConfig>().enabled;

    #[cfg(not(feature = "saas"))]
    false
}
