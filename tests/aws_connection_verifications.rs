use app::http::handlers::aws_connections;
use app::models::{AwsConnection, ConnectionStatus, ProvisionStep, Role, User, Workspace};
use app::testing::{member, sending_region};
use app::workflows::ConnectAws;
use laravel::Application;
use laravel::model::update;
use laravel::testing::prelude::*;
use laravel::workflow;

async fn connected(role: Role) -> laravel::Result<(User, Workspace, AwsConnection)> {
    let (user, workspace) = member(role).await?;
    sending_region(&workspace, "eu-west-1").await?;
    sending_region(&workspace, "us-east-1").await?;
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    ProvisionStep::track(connection.subject(), "sts:GetCallerIdentity", async { Ok(()) }, |_| {
        None
    })
    .await?;

    Ok((user, workspace, connection))
}

#[laravel::test]
async fn retesting_checks_every_region_again(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, mut connection) = connected(Role::Owner).await?;
    update!(connection {
        status: ConnectionStatus::Failed,
        last_error: Some("access denied".to_owned()),
    })
    .await?;

    app.post(route!(aws_connections::verifications::store, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(aws_connections::show, &workspace, &connection)?);

    workflows.assert_started_where::<ConnectAws>(|run| {
        run.connection_id == connection.id && run.regions == ["eu-west-1", "us-east-1"]
    });
    assert!(ProvisionStep::of(&[connection.subject()]).await?.is_empty());
    let connection = AwsConnection::find_or_fail(connection.id).await?;
    assert_eq!(connection.status, ConnectionStatus::Pending);
    assert_eq!(connection.last_error, None);

    Ok(())
}

#[laravel::test]
async fn retesting_while_a_test_runs_keeps_its_log(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace, mut connection) = connected(Role::Owner).await?;
    update!(connection {
        status: ConnectionStatus::Pending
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

#[laravel::test]
async fn developers_cannot_retest(app: Application) -> laravel::Result<()> {
    let (user, workspace, connection) = connected(Role::Developer).await?;

    app.post(route!(aws_connections::verifications::store, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}
