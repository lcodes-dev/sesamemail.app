use laravel::config::{Config, Section};

#[derive(Debug, Clone, Section)]
pub struct Sentry {
    #[env("SENTRY_DSN")]
    pub dsn: Option<String>,
}

impl Sentry {
    /// The DSN to report to, which only production has, so local runs and tests never reach the tracker.
    pub fn reporting_dsn(config: &Config) -> Option<String> {
        config
            .section::<Sentry>()
            .dsn
            .clone()
            .filter(|dsn| config.app.env.is_production() && !dsn.is_empty())
    }
}
