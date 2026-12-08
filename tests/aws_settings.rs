use app::http::handlers::settings;
use app::models::{AwsConnection, Role};
use app::testing::{member, sending_region};
use laravel::Application;
use laravel::testing::prelude::*;

#[laravel::test]
async fn admins_see_the_connection_and_its_regions(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Admin).await?;
    sending_region(&workspace, "eu-west-1").await?;
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();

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
    let (user, workspace) = member(Role::Developer).await?;

    app.get(route!(settings::aws::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}
