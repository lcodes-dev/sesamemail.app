use app::http::handlers::{aws_connections, settings};
use app::models::{AwsConnection, ConnectionStatus, Membership, ProvisionStep, Role, User, Workspace};
use app::testing::sending_region;
use app::workflows::ConnectAws;
use laravel::Application;
use laravel::model::update;
use laravel::testing::prelude::*;
use laravel::workflow;

async fn member(role: Role) -> laravel::Result<(User, Workspace, AwsConnection)> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .role(role)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;
    sending_region(&workspace, "eu-west-1").await?;
    sending_region(&workspace, "us-east-1").await?;
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();

    Ok((user, workspace, connection))
}

#[laravel::test]
async fn admins_see_the_connection_and_its_regions(app: Application) -> laravel::Result<()> {
    let (user, workspace, connection) = member(Role::Admin).await?;

    app.get(route!(settings::aws::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("settings/Aws")
        .equals("connection.id", connection.id.to_string())
        .equals("connection.credential_mode", "assume_role")
        .satisfies("external_id", |id: String| id.starts_with("sesame-"))
        .missing("connection.external_id")
        .missing("connection.secret_access_key")
        .first("regions", |region| region.equals("region", "eu-west-1").etc());

    Ok(())
}

#[laravel::test]
async fn developers_cannot_see_the_connection(app: Application) -> laravel::Result<()> {
    let (user, workspace, connection) = member(Role::Developer).await?;

    app.get(route!(settings::aws::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    app.post(route!(aws_connections::verifications::store, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn retesting_checks_every_region_again(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, connection) = member(Role::Owner).await?;
    ProvisionStep::track(connection.subject(), "sts:GetCallerIdentity", async { Ok(()) }, |_| {
        None
    })
    .await?;

    app.post(route!(aws_connections::verifications::store, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(aws_connections::show, &workspace, &connection)?);

    workflows.assert_started_where::<ConnectAws>(|run| {
        run.connection_id == connection.id
            && run.credential_version == connection.credential_version
            && run.regions == ["eu-west-1", "us-east-1"]
    });
    assert!(ProvisionStep::of(&[connection.subject()]).await?.is_empty());
    assert_eq!(
        AwsConnection::find_or_fail(connection.id).await?.status,
        ConnectionStatus::Pending
    );

    Ok(())
}

#[laravel::test]
async fn retesting_while_a_test_runs_keeps_its_log(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, mut connection) = member(Role::Owner).await?;
    update!(connection {
        status: ConnectionStatus::Pending
    })
    .await?;
    ProvisionStep::track(connection.subject(), "sts:GetCallerIdentity", async { Ok(()) }, |_| {
        None
    })
    .await?;

    app.post(route!(aws_connections::verifications::store, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(aws_connections::show, &workspace, &connection)?);

    workflows.assert_nothing_started();
    assert_eq!(ProvisionStep::of(&[connection.subject()]).await?.len(), 1);

    Ok(())
}
