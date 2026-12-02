use laravel::config::{Config, Env, Section};
use laravel::foundation::ServiceProvider;

#[derive(Clone, Debug, Section)]
pub struct SaasConfig {
    #[env("SAAS_ENABLED", default = false)]
    pub enabled: bool,
}

/// Always registered, so it must do nothing while `SAAS_ENABLED` is off...
pub struct Provider;

impl ServiceProvider for Provider {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }
}
