use laravel::Application;
use laravel::foundation::ApplicationBuilder;
use laravel::model::{create, update};
use serde_json::json;

use crate::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, Identity, IdentityKind, IdentityStatus, Membership,
    PolicyParameter, RegionStatus, Role, User, WiringStatus, Workspace, WorkspaceRegion, WorkspaceRegionStatus,
};
use laravel::str::Uuid;

use crate::services::aws::{ACCOUNT_ID, SesGateway, TenantResource};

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
            ("SES_REGIONS", ""),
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

/// A workspace region as `workspace.provision_region` leaves it: wired, active, with both configuration sets.
pub async fn sending_region(workspace: &Workspace, region: &str) -> laravel::Result<WorkspaceRegion> {
    let connection = match AwsConnection::of_workspace(workspace).await? {
        Some(connection) => connection,
        None => {
            create!(AwsConnection::factory() {
                workspace_id: Some(workspace.id),
                status: ConnectionStatus::Ready,
            })
            .await?
        }
    };
    let connection_region = wired_region(&connection, region).await?;

    active_region(workspace, &connection_region).await
}

/// A tenant workspace region on the platform's serving connection, with its SES tenant created in the fake.
pub async fn tenant_region(workspace: &Workspace, region: &str) -> laravel::Result<WorkspaceRegion> {
    let connection_region = serving_region(region).await?;
    let connection = connection_region.aws_connection().first_or_fail().await?;
    let mut workspace_region = active_region(workspace, &connection_region).await?;

    let ses = laravel::resolve::<dyn SesGateway>().await?;
    let target = connection.target(region);
    let name = format!("sesame-{}", workspace.slug);
    let arn = ses.create_tenant(&target, &name).await?;
    for set in [&workspace_region.config_set, &workspace_region.mktg_config_set] {
        let resource = TenantResource::ConfigurationSet(set.clone().unwrap_or_default());
        ses.associate_with_tenant(&target, &name, &resource).await?;
    }
    update!(workspace_region {
        ses_tenant_name: Some(name),
        ses_tenant_arn: Some(arn),
    })
    .await?;

    Ok(workspace_region)
}

/// A production region of the platform's serving connection, ready to take tenants.
pub async fn serving_region(region: &str) -> laravel::Result<ConnectionRegion> {
    fast_control_plane().await?;
    let connection = match AwsConnection::serving().await? {
        Some(connection) => connection,
        None => {
            create!(AwsConnection::factory() {
                workspace_id: None::<Uuid>,
                serves_tenants: true,
                status: ConnectionStatus::Ready,
            })
            .await?
        }
    };

    match connection
        .regions()
        .filter(ConnectionRegion::region.eq(region))
        .first()
        .await?
    {
        Some(connection_region) => Ok(connection_region),
        None => wired_region(&connection, region).await,
    }
}

async fn wired_region(connection: &AwsConnection, region: &str) -> laravel::Result<ConnectionRegion> {
    create!(ConnectionRegion {
        aws_connection_id: connection.id,
        region: region,
        status: RegionStatus::Production,
        wiring_status: WiringStatus::Ready,
        topic_arn: Some(format!("arn:aws:sns:{region}:{ACCOUNT_ID}:sesame-events")),
        queue_url: Some(format!("https://sqs.{region}.amazonaws.com/{ACCOUNT_ID}/sesame-events")),
        queue_arn: Some(format!("arn:aws:sqs:{region}:{ACCOUNT_ID}:sesame-events")),
        sending_enabled: true,
        max_24h: 50_000.0,
        max_rate: 14.0,
    })
    .await
}

async fn active_region(
    workspace: &Workspace,
    connection_region: &ConnectionRegion,
) -> laravel::Result<WorkspaceRegion> {
    create!(WorkspaceRegion {
        workspace_id: workspace.id,
        connection_region_id: connection_region.id,
        region: &connection_region.region,
        status: WorkspaceRegionStatus::Active,
        config_set: Some(format!("sesame-{}", workspace.slug)),
        mktg_config_set: Some(format!("sesame-{}-mktg", workspace.slug)),
    })
    .await
}

pub async fn identity(region: &WorkspaceRegion, kind: IdentityKind, name: &str) -> laravel::Result<Identity> {
    let connection_region = region.connection_region().first_or_fail().await?;

    create!(Identity {
        workspace_id: region.workspace_id,
        workspace_region_id: region.id,
        aws_connection_id: connection_region.aws_connection_id,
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
