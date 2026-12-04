use std::time::{Duration, Instant};

use app::http::handlers::identities;
use app::models::{
    AwsConnection, IdentityKind, PolicyParameter, ProvisionStep, Role, StepStatus, Workspace, WorkspaceMode,
    WorkspaceRegion, WorkspaceRegionStatus,
};
use app::services::aws::{FakeAws, SesGateway, TenantResource};
use app::testing::{member, tenant_region};
use app::workflows::{ProvisionWorkspaceRegion, VerifyIdentity};
use laravel::Application;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use serde_json::json;

/// A new tenant's region, waiting for `workspace.provision_region`, next to a tenant already on the account.
async fn provisioning_tenant() -> laravel::Result<(AwsConnection, Workspace, WorkspaceRegion)> {
    let existing = Workspace::factory().tenant().create().await?;
    let connection_region_id = tenant_region(&existing, "eu-west-1").await?.connection_region_id;
    let workspace = Workspace::factory().tenant().create().await?;
    let region = create!(WorkspaceRegion {
        workspace_id: workspace.id,
        connection_region_id: connection_region_id,
        region: "eu-west-1",
        status: WorkspaceRegionStatus::Provisioning,
    })
    .await?;

    Ok((AwsConnection::serving().await?.unwrap(), workspace, region))
}

#[laravel::test]
async fn tenant_regions_get_an_ses_tenant_with_both_configuration_sets(app: Application) -> laravel::Result<()> {
    let (connection, workspace, region) = provisioning_tenant().await?;

    app.workflow(ProvisionWorkspaceRegion {
        workspace_region_id: region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_completed();

    let region = WorkspaceRegion::find_or_fail(region.id).await?;
    let tenant = format!("sesame-{}", workspace.slug);
    assert_eq!(region.status, WorkspaceRegionStatus::Active);
    assert_eq!(region.ses_tenant_name.as_deref(), Some(tenant.as_str()));
    assert!(region.ses_tenant_arn.is_some());

    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(
        fake.tenant_associations("eu-west-1", &tenant),
        [
            TenantResource::ConfigurationSet(tenant.clone()),
            TenantResource::ConfigurationSet(format!("{tenant}-mktg")),
        ]
    );
    assert_eq!(
        fake.tenant_reputation_policy("eu-west-1", &tenant).as_deref(),
        Some("arn:aws:ses:eu-west-1:aws:reputation-policy/standard")
    );
    let log = ProvisionStep::of(&[region.subject()]).await?;
    assert_eq!(log.len(), 8);
    assert!(log.iter().all(|step| step.status == StepStatus::Ok));

    Ok(())
}

#[laravel::test]
async fn tenant_provisioning_keeps_to_the_control_plane_rate(app: Application) -> laravel::Result<()> {
    let (connection, _, first) = provisioning_tenant().await?;
    let mut regions = vec![first];
    for _ in 0..2 {
        regions.push(
            create!(WorkspaceRegion {
                workspace_id: Workspace::factory().tenant().create().await?.id,
                connection_region_id: regions[0].connection_region_id,
                region: "eu-west-1",
                status: WorkspaceRegionStatus::Provisioning,
            })
            .await?,
        );
    }
    let mut rate = PolicyParameter::find_or_fail("aws.control_plane_rps").await?;
    update!(rate { value: json!(10) }).await?;
    let fake = app.resolve::<FakeAws>().await;
    let before = fake.calls_to("ses:CreateTenant");

    let started = Instant::now();
    for region in &regions {
        app.workflow(ProvisionWorkspaceRegion {
            workspace_region_id: region.id,
            credential_version: connection.credential_version,
        })
        .await
        .assert_completed();
    }

    assert_eq!(fake.calls_to("ses:CreateTenant") - before, 3);
    let calls = 3 * 8;
    assert!(started.elapsed() >= Duration::from_secs_f64((calls - 1) as f64 / 10.0));

    Ok(())
}

#[laravel::test]
async fn tenant_identities_are_associated_with_the_tenant(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().tenant().create().await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;
    let identity = app::testing::identity(&region, IdentityKind::Domain, "acme.io").await?;

    app.workflow(VerifyIdentity {
        identity_id: identity.id,
    })
    .await;

    let associations = app
        .resolve::<FakeAws>()
        .await
        .tenant_associations("eu-west-1", region.ses_tenant_name.as_deref().unwrap());
    assert!(associations.contains(&TenantResource::Identity("acme.io".to_owned())));

    Ok(())
}

#[laravel::test]
async fn deleting_a_tenant_identity_dissociates_it_first(app: Application) -> laravel::Result<()> {
    let (user, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        mode: WorkspaceMode::Tenant
    })
    .await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;
    let identity = app::testing::identity(&region, IdentityKind::Domain, "acme.io").await?;
    app.workflow(VerifyIdentity {
        identity_id: identity.id,
    })
    .await;

    app.delete(route!(identities::destroy, &workspace, &identity)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    let fake = app.resolve::<FakeAws>().await;
    let tenant = region.ses_tenant_name.as_deref().unwrap();
    assert!(
        !fake
            .tenant_associations("eu-west-1", tenant)
            .contains(&identity.tenant_resource())
    );
    let target = AwsConnection::serving().await?.unwrap().target("eu-west-1");
    assert!(fake.email_identity(&target, "acme.io").await?.is_none());

    Ok(())
}
