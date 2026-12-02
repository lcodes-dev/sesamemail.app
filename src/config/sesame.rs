use laravel::config::Section;

#[derive(Debug, Clone, Section)]
pub struct Sesame {
    #[env("AWS_REGION", default = "eu-west-1")]
    pub aws_region: String,

    /// Creates the first platform owner at boot, for installs that can't open `/setup`.
    #[env("ADMIN_EMAIL")]
    pub admin_email: Option<String>,
    #[env("ADMIN_PASSWORD")]
    pub admin_password: Option<String>,
    #[env("ADMIN_WORKSPACE")]
    pub admin_workspace: Option<String>,
}
