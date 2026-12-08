use laravel::config::Section;

/// The `smtp` mailer, for Sesame's own mail when `MAIL_MAILER=smtp`.
#[derive(Debug, Clone, Section)]
pub struct Smtp {
    /// `smtps` for TLS from the start; `smtp` upgrades with STARTTLS when the server offers it.
    #[env("MAIL_SCHEME", default = "smtp")]
    pub scheme: String,
    #[env("MAIL_HOST", default = "127.0.0.1")]
    pub host: String,
    #[env("MAIL_PORT", default = 587)]
    pub port: u16,
    #[env("MAIL_USERNAME")]
    pub username: Option<String>,
    #[env("MAIL_PASSWORD")]
    pub password: Option<String>,
}
