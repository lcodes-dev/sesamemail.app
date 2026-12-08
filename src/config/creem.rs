use laravel::config::Section;

/// Billing through Creem. Off unless `BILLING=creem`, so a self-hosted install sends without any of it.
#[derive(Debug, Clone, Section)]
pub struct Creem {
    #[env("BILLING")]
    pub billing: Option<String>,
    #[env("CREEM_API_KEY")]
    pub api_key: Option<String>,
    #[env("CREEM_WEBHOOK_SECRET")]
    pub webhook_secret: Option<String>,
    #[env("CREEM_TEST_MODE", default = false)]
    pub test_mode: bool,
    /// Each plan and interval's product, as `send_monthly=prod_…,send_yearly=prod_…,…`.
    #[env("CREEM_PRODUCTS", default = "")]
    pub products: String,
}

impl Creem {
    pub fn enabled(&self) -> bool {
        self.billing.as_deref() == Some("creem")
    }

    pub fn base_url(&self) -> &'static str {
        if self.test_mode {
            "https://test-api.creem.io"
        } else {
            "https://api.creem.io"
        }
    }
}
