use laravel::config::filesystems::{Filesystems, S3Disk};
use laravel::config::{self, Env};

#[config::section]
fn filesystems(env: &Env) -> Filesystems {
    let mut filesystems = Filesystems::from_env(env);

    filesystems.add_disk(
        "aws_templates",
        S3Disk::new(
            env.get::<String>("AWS_TEMPLATE_BUCKET").unwrap_or_default(),
            env.get::<String>("AWS_ONBOARDING_REGION")
                .unwrap_or_else(|| "us-east-1".to_owned()),
        ),
    );

    filesystems
}
