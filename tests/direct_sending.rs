use app::http::handlers::direct_sending;
use app::models::{Membership, Role, User, Workspace};
use app::testing::{member, sending_region};
use laravel::testing::prelude::*;

#[laravel::test]
async fn byo_workspaces_see_their_smtp_hosts_and_configuration_sets(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    sending_region(&workspace, "eu-west-1").await?;

    app.get(route!(direct_sending::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("direct_sending/Show")
        .equals("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com")
        .equals("regions.0.configuration_set", format!("sesame-{}", workspace.slug));

    Ok(())
}

#[laravel::test]
async fn tenant_workspaces_have_no_direct_sending(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().tenant().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(direct_sending::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}
