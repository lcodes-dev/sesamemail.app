use app::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, IdentityKind, PolicyParameter, ProvisionStep, RegionStatus,
    StepStatus, WiringStatus, Workspace, WorkspaceRegion, WorkspaceRegionStatus,
};
use app::services::aws::FakeAws;
use app::testing::fast_control_plane;
use app::workflows::{ConnectAws, ProvisionWorkspaceRegion, WireRegion};
use laravel::Application;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

async fn connect(app: &Application, regions: &[&str]) -> laravel::Result<AwsConnection> {
    fast_control_plane().await?;
    let connection = AwsConnection::factory().create().await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions: regions.iter().map(|region| region.to_string()).collect(),
        discover: false,
    })
    .await
    .assert_completed();

    AwsConnection::find_or_fail(connection.id).await
}

#[laravel::test]
async fn connecting_reads_the_account_in_each_region(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();

    let connection = connect(&app, &["eu-west-1", "us-east-1"]).await?;

    assert_eq!(connection.status, ConnectionStatus::Ready);
    assert_eq!(connection.account_id.as_deref(), Some("123456789012"));
    assert!(connection.last_verified_at.is_some());

    let regions = connection
        .regions()
        .order_by(ConnectionRegion::region.asc())
        .get()
        .await?;
    assert_eq!(regions[0].region, "eu-west-1");
    assert_eq!(regions[0].status, RegionStatus::Production);
    assert_eq!(regions[0].max_24h, 50_000.0);
    assert_eq!(regions[1].status, RegionStatus::Sandbox);
    assert_eq!(regions[1].max_rate, 1.0);

    let log: Vec<_> = ProvisionStep::of(&[connection.subject()])
        .await?
        .into_iter()
        .map(|step| (step.label, step.detail))
        .collect();
    assert_eq!(
        log,
        [
            (
                "sts:GetCallerIdentity".to_owned(),
                Some("account 123456789012".to_owned())
            ),
            (
                "ses:GetAccount eu-west-1".to_owned(),
                Some("production · 50,000 / day".to_owned())
            ),
            (
                "ses:GetAccount us-east-1".to_owned(),
                Some("sandbox · 200 / day".to_owned())
            ),
        ]
    );

    workflows.assert_started_times::<WireRegion>(2);
    for region in regions {
        workflows.assert_started_where::<WireRegion>(|run| run.connection_region_id == region.id);
    }

    Ok(())
}

#[laravel::test]
async fn discovery_keeps_the_regions_the_account_uses(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let workspace = create!(Workspace::factory() { home_region: "ap-south-1" }).await?;
    let connection = create!(AwsConnection::factory() { workspace_id: Some(workspace.id) }).await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions: vec!["eu-west-1".to_owned(), "us-east-1".to_owned(), "ap-south-1".to_owned()],
        discover: true,
    })
    .await
    .assert_completed();

    let regions: Vec<String> = connection
        .sorted_regions()
        .await?
        .into_iter()
        .map(|region| region.region)
        .collect();
    assert_eq!(regions, ["ap-south-1", "eu-west-1"]);
    workflows.assert_started_times::<WireRegion>(2);

    Ok(())
}

#[laravel::test]
async fn an_aws_account_connects_to_one_workspace_only(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    create!(AwsConnection::factory() {
        account_id: "123456789012",
        status: ConnectionStatus::Ready,
    })
    .await?;
    fast_control_plane().await?;
    let connection = AwsConnection::factory().create().await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions: vec!["eu-west-1".to_owned()],
        discover: false,
    })
    .await
    .assert_failed()
    .assert_step_tries("verify identity", 1);

    let connection = AwsConnection::find_or_fail(connection.id).await?;
    assert_eq!(connection.status, ConnectionStatus::Failed);
    assert_eq!(
        connection.last_error.as_deref(),
        Some("this AWS account is already connected to Sesame")
    );
    assert!(connection.account_id.is_none());
    assert!(!connection.regions().exists().await?);

    Ok(())
}

#[laravel::test]
async fn wiring_creates_the_event_pipeline(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let connection = connect(&app, &["eu-west-1"]).await?;
    let region = connection.regions().first().await?.unwrap();

    app.workflow(WireRegion {
        connection_region_id: region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_completed();

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.wiring_status, WiringStatus::Ready);
    assert_eq!(
        region.topic_arn.as_deref(),
        Some("arn:aws:sns:eu-west-1:123456789012:sesame-events")
    );
    assert_eq!(
        region.queue_url.as_deref(),
        Some("https://sqs.eu-west-1.amazonaws.com/123456789012/sesame-events")
    );
    assert!(region.subscription_arn.is_some());

    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("sns:CreateTopic"), 1);
    assert_eq!(fake.calls_to("sqs:CreateQueue"), 2);
    assert_eq!(fake.calls_to("sns:Subscribe"), 1);
    assert_eq!(fake.calls_to("ses:PutAccountSuppressionAttributes"), 1);

    let steps = ProvisionStep::of(&[connection.subject()]).await?;
    assert!(steps.iter().all(|step| step.status == StepStatus::Ok));
    assert!(
        steps
            .iter()
            .any(|step| step.label == "sqs:CreateQueue sesame-events-dlq · eu-west-1")
    );

    let workspace_region = WorkspaceRegion::first_where(WorkspaceRegion::connection_region_id.eq(region.id))
        .await?
        .unwrap();
    assert_eq!(Some(workspace_region.workspace_id), connection.workspace_id);
    assert_eq!(workspace_region.status, WorkspaceRegionStatus::Provisioning);
    workflows.assert_started_where::<ProvisionWorkspaceRegion>(|run| run.workspace_region_id == workspace_region.id);

    Ok(())
}

#[laravel::test]
async fn a_missing_permission_fails_the_region_and_names_the_action(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let connection = connect(&app, &["eu-west-1"]).await?;
    let region = connection.regions().first().await?.unwrap();
    let fake = app.resolve::<FakeAws>().await;
    fake.deny("sns:CreateTopic");

    app.workflow(WireRegion {
        connection_region_id: region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_failed()
    .assert_step_tries("create topic", 1);

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.wiring_status, WiringStatus::Failed);
    assert_eq!(
        region.wiring_error.as_deref(),
        Some("access denied — add sns:CreateTopic to the IAM policy")
    );

    let failed = ProvisionStep::of(&[connection.subject()])
        .await?
        .into_iter()
        .find(|step| step.status == StepStatus::Failed)
        .unwrap();
    assert_eq!(failed.label, "sns:CreateTopic sesame-events · eu-west-1");
    assert_eq!(
        failed.detail.as_deref(),
        Some("access denied — add sns:CreateTopic to the IAM policy")
    );

    Ok(())
}

#[laravel::test]
async fn a_run_stops_once_newer_credentials_are_saved(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    fast_control_plane().await?;
    let mut connection = AwsConnection::factory().create().await?;
    let stale = connection.credential_version;
    update!(connection {
        credential_version: stale + 1,
        status: ConnectionStatus::Pending,
    })
    .await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: stale,
        regions: vec!["eu-west-1".to_owned()],
        discover: false,
    })
    .await
    .assert_failed()
    .assert_step_tries("verify identity", 1);

    let connection = AwsConnection::find_or_fail(connection.id).await?;
    assert_eq!(connection.status, ConnectionStatus::Pending);
    assert!(connection.last_error.is_none());
    assert!(connection.account_id.is_none());

    Ok(())
}

#[laravel::test]
async fn throttled_steps_get_a_larger_retry_budget(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let connection = AwsConnection::factory().create().await?;
    let mut rate = PolicyParameter::find("aws.control_plane_rps").await?.unwrap();
    update!(rate { value: json!(0.0001) }).await?;
    app::services::aws::limiter::acquire(&connection.id.to_string(), "eu-west-1", std::time::Duration::ZERO).await?;

    let run = app
        .workflow(ConnectAws {
            connection_id: connection.id,
            credential_version: connection.credential_version,
            regions: vec!["eu-west-1".to_owned()],
            discover: false,
        })
        .await;

    for _ in 0..3 {
        app.travel(6.seconds());
        run.advance().await;
    }
    run.assert_retrying("read account eu-west-1");

    let line = ProvisionStep::of(&[connection.subject()])
        .await?
        .into_iter()
        .find(|step| step.label == "ses:GetAccount eu-west-1")
        .unwrap();
    assert_eq!(line.status, StepStatus::Running);

    Ok(())
}

async fn wired(app: &Application) -> laravel::Result<(AwsConnection, WorkspaceRegion)> {
    let _workflows = workflow::fake();
    let connection = connect(app, &["eu-west-1"]).await?;
    let region = connection.regions().first().await?.unwrap();

    app.workflow(WireRegion {
        connection_region_id: region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_completed();

    let workspace_region = WorkspaceRegion::first_where(WorkspaceRegion::connection_region_id.eq(region.id))
        .await?
        .unwrap();

    Ok((connection, workspace_region))
}

#[laravel::test]
async fn provisioning_creates_both_configuration_sets(app: Application) -> laravel::Result<()> {
    let (connection, workspace_region) = wired(&app).await?;
    let workspace = Workspace::find_or_fail(workspace_region.workspace_id).await?;
    let provision = ProvisionWorkspaceRegion {
        workspace_region_id: workspace_region.id,
        credential_version: connection.credential_version,
    };

    app.workflow(provision).await.assert_completed();

    let workspace_region = WorkspaceRegion::find_or_fail(workspace_region.id).await?;
    let transactional = format!("sesame-{}", workspace.slug);
    let marketing = format!("sesame-{}-mktg", workspace.slug);
    assert_eq!(workspace_region.status, WorkspaceRegionStatus::Active);
    assert_eq!(workspace_region.config_set.as_deref(), Some(transactional.as_str()));
    assert_eq!(workspace_region.mktg_config_set.as_deref(), Some(marketing.as_str()));

    let fake = app.resolve::<FakeAws>().await;
    let events = fake
        .event_destination("eu-west-1", &transactional, "sesame-events")
        .unwrap();
    assert_eq!(events.topic_arn, "arn:aws:sns:eu-west-1:123456789012:sesame-events");
    assert!(events.event_types.contains(&"BOUNCE".to_owned()));
    assert!(!events.event_types.contains(&"OPEN".to_owned()));
    let engagement = fake
        .event_destination("eu-west-1", &marketing, "sesame-events")
        .unwrap();
    assert!(engagement.event_types.contains(&"CLICK".to_owned()));

    let log = ProvisionStep::of(&[workspace_region.subject()]).await?;
    assert_eq!(log.len(), 4);
    assert!(log.iter().all(|step| step.status == StepStatus::Ok));

    Ok(())
}

#[laravel::test]
async fn provisioning_again_changes_nothing(app: Application) -> laravel::Result<()> {
    let (connection, workspace_region) = wired(&app).await?;

    for _ in 0..2 {
        app.workflow(ProvisionWorkspaceRegion {
            workspace_region_id: workspace_region.id,
            credential_version: connection.credential_version,
        })
        .await
        .assert_completed();
    }

    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("ses:CreateConfigurationSetEventDestination"), 2);
    assert_eq!(fake.calls_to("ses:UpdateConfigurationSetEventDestination"), 0);

    Ok(())
}

#[laravel::test]
async fn provisioning_names_a_missing_permission(app: Application) -> laravel::Result<()> {
    let (connection, workspace_region) = wired(&app).await?;
    app.resolve::<FakeAws>().await.deny("ses:CreateConfigurationSet");

    app.workflow(ProvisionWorkspaceRegion {
        workspace_region_id: workspace_region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_failed()
    .assert_step_tries("create transactional configuration set", 1);

    let workspace_region = WorkspaceRegion::find_or_fail(workspace_region.id).await?;
    assert_eq!(workspace_region.status, WorkspaceRegionStatus::Failed);
    assert_eq!(
        workspace_region.provision_error.as_deref(),
        Some("access denied — add ses:CreateConfigurationSet to the IAM policy")
    );

    Ok(())
}

#[laravel::test]
async fn a_superseded_provisioning_run_leaves_the_region_alone(app: Application) -> laravel::Result<()> {
    let (mut connection, workspace_region) = wired(&app).await?;
    let stale = connection.credential_version;
    update!(connection {
        credential_version: stale + 1,
    })
    .await?;

    app.workflow(ProvisionWorkspaceRegion {
        workspace_region_id: workspace_region.id,
        credential_version: stale,
    })
    .await
    .assert_failed();

    let workspace_region = WorkspaceRegion::find_or_fail(workspace_region.id).await?;
    assert_eq!(workspace_region.status, WorkspaceRegionStatus::Provisioning);
    assert!(workspace_region.provision_error.is_none());

    Ok(())
}

#[laravel::test]
async fn a_different_account_is_refused_while_domains_remain(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    fast_control_plane().await?;
    let workspace = Workspace::factory().create().await?;
    let region = app::testing::sending_region(&workspace, "eu-west-1").await?;
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    let mut identity = app::testing::identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(identity {
        account_id: Some("999999999999"),
    })
    .await?;

    app.workflow(ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions: vec!["eu-west-1".to_owned()],
        discover: false,
    })
    .await
    .assert_failed();

    let connection = AwsConnection::find_or_fail(connection.id).await?;
    assert_eq!(connection.status, ConnectionStatus::Failed);
    assert!(connection.last_error.unwrap().contains("another AWS account"));

    Ok(())
}
