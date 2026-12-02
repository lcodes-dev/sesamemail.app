use app::models::{AuditLog, Membership, PlatformRole, Role, User, Workspace};
use laravel::Application;
use laravel::testing::prelude::*;

fn setup_form() -> serde_json::Value {
    json!({
        "name": "Ada Lovelace",
        "email": "Ada@Example.com",
        "password": "correct horse battery",
        "password_confirmation": "correct horse battery",
        "workspace": "Acme",
    })
}

#[laravel::test]
async fn a_fresh_install_shows_setup(app: Application) {
    app.get("/setup").await.assert_ok().assert_inertia().component("Setup");
}

#[laravel::test]
async fn setup_is_gone_once_someone_has_an_account(app: Application) -> laravel::Result<()> {
    User::factory().create().await?;

    app.get("/setup").await.assert_not_found();
    app.post("/setup").json(setup_form()).await.assert_not_found();
    assert_eq!(User::query().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn setup_creates_the_owner_and_their_workspace(app: Application) -> laravel::Result<()> {
    app.post("/setup").form(setup_form()).await.assert_redirect_to("/");

    let user = User::first_where(User::email.eq("ada@example.com")).await?.unwrap();
    assert_eq!(user.platform_role, Some(PlatformRole::Owner));

    let workspace = Workspace::first_where(Workspace::name.eq("Acme")).await?.unwrap();
    assert_eq!(workspace.slug, "acme");
    assert_eq!(workspace.mode, contracts::WorkspaceMode::Byo);
    assert_eq!(workspace.home_region, "eu-west-1");

    let membership = Membership::active(workspace.id, user.id).await?.unwrap();
    assert_eq!(membership.role, Role::Owner);

    let audit = AuditLog::first_where(AuditLog::action.eq("setup.completed"))
        .await?
        .unwrap();
    assert_eq!(audit.workspace_id, Some(workspace.id));

    app.get("/").acting_as(&user).await.assert_redirect_to("/w/acme");

    Ok(())
}

#[laravel::test]
async fn the_workspace_is_named_after_the_owner_when_left_blank(app: Application) -> laravel::Result<()> {
    let mut form = setup_form();
    form["workspace"] = json!("");

    app.post("/setup").form(&form).await.assert_redirect_to("/");

    assert!(
        Workspace::first_where(Workspace::slug.eq("ada-lovelace"))
            .await?
            .is_some()
    );

    Ok(())
}

#[laravel::test]
async fn setup_requires_a_confirmed_password(app: Application) -> laravel::Result<()> {
    let mut form = setup_form();
    form["password_confirmation"] = json!("something else");

    app.post("/setup").json(&form).await.assert_invalid(&["password"]);
    assert_eq!(User::query().count().await?, 0);

    Ok(())
}

#[cfg(feature = "saas")]
fn saas_app() -> Application {
    app::testing::configure().with_env("SAAS_ENABLED", "true").create()
}

#[cfg(feature = "saas")]
#[laravel::test(app = saas_app)]
async fn with_saas_setup_creates_only_the_platform_owner(app: Application) -> laravel::Result<()> {
    app.post("/setup").form(setup_form()).await.assert_redirect_to("/");

    let user = User::first_where(User::email.eq("ada@example.com")).await?.unwrap();
    assert_eq!(user.platform_role, Some(PlatformRole::Owner));
    assert_eq!(Workspace::query().count().await?, 0);

    app.get("/").acting_as(&user).await.assert_redirect_to("/admin");
    app.get("/admin")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("admin/Overview");

    Ok(())
}

#[laravel::test]
async fn the_admin_console_is_hidden_from_workspace_users(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.get("/admin").acting_as(&user).await.assert_not_found();

    Ok(())
}

fn app_with_admin_env() -> Application {
    app::testing::configure()
        .with_envs([
            ("ADMIN_EMAIL", "ops@example.com"),
            ("ADMIN_PASSWORD", "correct horse battery"),
            ("ADMIN_WORKSPACE", "Ops"),
        ])
        .create()
}

#[laravel::test(app = app_with_admin_env)]
async fn the_admin_env_vars_complete_setup_at_boot(_app: Application) -> laravel::Result<()> {
    let user = User::first_where(User::email.eq("ops@example.com")).await?.unwrap();

    assert_eq!(user.name, "ops");
    assert_eq!(user.platform_role, Some(PlatformRole::Owner));
    assert!(Workspace::first_where(Workspace::slug.eq("ops")).await?.is_some());
    assert!(app::actions::setup::complete_from_env().await?.is_none());

    Ok(())
}
