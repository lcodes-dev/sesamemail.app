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
    #[env("CREEM_PRODUCT_OWN_AWS")]
    pub own_aws_product: Option<String>,
    #[env("CREEM_PRODUCT_MANAGED")]
    pub managed_product: Option<String>,
    #[env("CREEM_METER_EVENT", default = "emails_sent")]
    pub meter_event: String,
    #[env("CREEM_INCLUDED_EMAILS", default = 1000)]
    pub included_emails: i64,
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
