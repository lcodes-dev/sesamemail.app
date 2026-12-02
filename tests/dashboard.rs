use app::http::handlers::dashboard;
use app::models::{Membership, Role, User, Workspace};
use laravel::model::create;
use laravel::testing::prelude::*;

#[laravel::test]
async fn members_see_their_workspace_dashboard(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Dashboard")
        .equals("workspace.slug", workspace.slug.as_str())
        .equals("workspace.role", "developer")
        .equals("workspace.mode", "byo")
        .has_count("workspaces", 1);

    Ok(())
}

#[laravel::test]
async fn other_workspaces_are_not_found(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    Membership::factory().for_(Membership::user, &user).create().await?;
    let other = Workspace::factory().create().await?;

    app.get(route!(dashboard::show, &other)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn pending_invitations_do_not_grant_access(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .invited()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn guests_cannot_open_a_workspace(app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().create().await?;

    app.get(route!(dashboard::show, &workspace)?)
        .header("accept", "application/json")
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn users_without_a_workspace_are_told_so(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("NoWorkspace");

    Ok(())
}

#[laravel::test]
async fn home_opens_the_first_workspace_by_name(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    for name in ["Zeta", "Acme"] {
        let workspace = create!(Workspace::factory() { name: name }).await?;
        Membership::factory()
            .for_(Membership::user, &user)
            .for_(Membership::workspace, &workspace)
            .create()
            .await?;
    }
    let acme = Workspace::first_where(Workspace::name.eq("Acme")).await?.unwrap();

    app.get("/")
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(dashboard::show, &acme)?);

    Ok(())
}
