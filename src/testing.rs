use laravel::Application;
use laravel::foundation::ApplicationBuilder;
use laravel::model::{create, update};
use serde_json::json;

use crate::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, Identity, IdentityKind, IdentityStatus, Membership,
    PolicyParameter, RegionStatus, Role, User, WiringStatus, Workspace,
};

use crate::services::aws::{ACCOUNT_ID, queue_url};

/// Create a fresh application for tests, reading `.env.testing` or `.env` with the overrides below.
pub fn create() -> Application {
    configure().create()
}

pub fn configure() -> ApplicationBuilder {
    crate::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            ("APP_ENV", "testing"),
            ("APP_DEBUG", "true"),
            ("AWS_DRIVER", "fake"),
            ("AWS_REGION", "eu-west-1"),
            ("SES_REGIONS", "eu-west-1"),
            ("AWS_TEMPLATE_BUCKET", ""),
            ("AWS_PROFILE", ""),
            ("SAAS_ENABLED", "false"),
            ("BILLING", ""),
            ("BCRYPT_ROUNDS", "4"),
            ("BROADCAST_CONNECTION", "discard"),
            ("CACHE_STORE", "memory"),
            ("FEATURE_STORE", "memory"),
            ("INERTIA_SSR", "false"),
            ("MAIL_MAILER", "log"),
            ("OTEL_SDK_DISABLED", "true"),
            ("QUEUE_CONNECTION", "sync"),
            ("SEARCH_ENGINE", "database"),
            ("SESSION_DRIVER", "memory"),
            ("SMS_SENDER", "log"),
            ("WORKFLOW_STORE", "memory"),
        ])
        .refresh_database()
}

pub async fn member(role: Role) -> laravel::Result<(User, Workspace)> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .role(role)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    Ok((user, workspace))
}

pub async fn fast_control_plane() -> laravel::Result<()> {
    let mut rate = PolicyParameter::find("aws.control_plane_rps").await?.unwrap();
    update!(rate { value: json!(1000) }).await.map(drop)
}

/// A region as `aws.wire_region` leaves it: wired, in production, with both configuration sets.
pub async fn sending_region(workspace: &Workspace, region: &str) -> laravel::Result<ConnectionRegion> {
    let connection = match AwsConnection::of_workspace(workspace).await? {
        Some(connection) => connection,
        None => {
            create!(AwsConnection::factory() {
                workspace_id: workspace.id,
                status: ConnectionStatus::Ready,
            })
            .await?
        }
    };

    create!(ConnectionRegion {
        aws_connection_id: connection.id,
        workspace_id: workspace.id,
        region: region,
        status: RegionStatus::Production,
        wiring_status: WiringStatus::Ready,
        topic_arn: Some(format!("arn:aws:sns:{region}:{ACCOUNT_ID}:sesame-events")),
        queue_url: Some(queue_url(region, "sesame-events")),
        queue_arn: Some(format!("arn:aws:sqs:{region}:{ACCOUNT_ID}:sesame-events")),
        config_set: Some(format!("sesame-{}", workspace.slug)),
        mktg_config_set: Some(format!("sesame-{}-mktg", workspace.slug)),
        sending_enabled: true,
        max_24h: 50_000.0,
        max_rate: 14.0,
    })
    .await
}

pub async fn identity(region: &ConnectionRegion, kind: IdentityKind, name: &str) -> laravel::Result<Identity> {
    create!(Identity {
        workspace_id: region.workspace_id,
        connection_region_id: region.id,
        aws_connection_id: region.aws_connection_id,
        region: &region.region,
        kind: kind,
        name: name,
        status: IdentityStatus::Pending,
        verify_deadline_at: Identity::verify_deadline().await?,
    })
    .await
}

/// A verified domain in an active eu-west-1 region, so the workspace can send as any address at it.
pub async fn verified_domain(workspace: &Workspace, domain: &str) -> laravel::Result<Identity> {
    let region = sending_region(workspace, "eu-west-1").await?;
    let mut identity = identity(&region, IdentityKind::Domain, domain).await?;
    update!(identity {
        status: IdentityStatus::Verified
    })
    .await?;

    Ok(identity)
}
