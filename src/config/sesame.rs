use std::str::FromStr;

use laravel::config::Section;

#[derive(Debug, Clone, Section)]
pub struct Sesame {
    #[env("AWS_REGION", default = "eu-west-1")]
    pub aws_region: String,
    #[env("AWS_DRIVER", default = AwsDriver::Real)]
    pub aws_driver: AwsDriver,
    #[env("ALLOW_FAKE_AWS", default = false)]
    pub allow_fake_aws: bool,

    /// Creates the first platform owner at boot, for installs that can't open `/setup`.
    #[env("ADMIN_EMAIL")]
    pub admin_email: Option<String>,
    #[env("ADMIN_PASSWORD")]
    pub admin_password: Option<String>,
    #[env("ADMIN_WORKSPACE")]
    pub admin_workspace: Option<String>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AwsDriver {
    Real,
    Fake,
}

impl FromStr for AwsDriver {
    type Err = String;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        match value {
            "real" => Ok(Self::Real),
            "fake" => Ok(Self::Fake),
            other => Err(format!("AWS_DRIVER must be `real` or `fake`, not `{other}`")),
        }
    }
}
