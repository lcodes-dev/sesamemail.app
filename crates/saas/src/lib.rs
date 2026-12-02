use laravel::config::{Config, Env, Section};
use laravel::foundation::ServiceProvider;

#[derive(Clone, Debug, Section)]
pub struct SaasConfig {
    #[env("SAAS_ENABLED", default = false)]
    pub enabled: bool,
}

/// Registers the SaaS module. Always added; it must register nothing while `SAAS_ENABLED` is off.
pub struct Provider;

impl ServiceProvider for Provider {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }
}
