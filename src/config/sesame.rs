use std::str::FromStr;

use laravel::config::Section;

#[derive(Debug, Clone, Section)]
pub struct Sesame {
    #[env("SAAS_ENABLED", default = false)]
    pub saas_enabled: bool,
    #[env("AWS_REGION", default = "eu-west-1")]
    pub aws_region: String,
    #[env("AWS_DRIVER", default = AwsDriver::Real)]
    pub aws_driver: AwsDriver,
    /// A profile from `~/.aws` for this server's own credentials; unset, the SDK's usual chain finds them.
    #[env("AWS_PROFILE")]
    pub aws_profile: Option<String>,
    #[env("ALLOW_FAKE_AWS", default = false)]
    pub allow_fake_aws: bool,
    #[env("SES_REGIONS", separator = ",")]
    pub ses_regions: Vec<String>,
    #[env("ALLOW_STATIC_KEYS", default = true)]
    pub allow_static_keys: bool,
    /// Where `aws:publish-template` puts the CloudFormation template that quick-create links open.
    #[env("AWS_TEMPLATE_BUCKET")]
    pub aws_template_bucket: Option<String>,
    /// IAM is global, so every stack launches here, next to the topic it reports back to.
    #[env("AWS_ONBOARDING_REGION", default = "us-east-1")]
    pub aws_onboarding_region: String,

    #[env("ADMIN_EMAIL")]
    pub admin_email: Option<String>,
    #[env("ADMIN_PASSWORD")]
    pub admin_password: Option<String>,
    #[env("ADMIN_WORKSPACE")]
    pub admin_workspace: Option<String>,
}

impl Sesame {
    pub fn template_bucket_url(&self) -> Option<String> {
        let bucket = self
            .aws_template_bucket
            .as_deref()
            .filter(|bucket| !bucket.is_empty())?;

        Some(format!(
            "https://{bucket}.s3.{}.amazonaws.com",
            self.aws_onboarding_region
        ))
    }

    pub fn offered_regions(&self) -> Vec<String> {
        let regions: Vec<String> = self
            .ses_regions
            .iter()
            .map(|region| region.trim().to_owned())
            .filter(|region| !region.is_empty())
            .collect();

        if regions.is_empty() {
            vec![self.aws_region.clone()]
        } else {
            regions
        }
    }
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
