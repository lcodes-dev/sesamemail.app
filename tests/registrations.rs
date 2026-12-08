use app::mail::VerifyEmail;
use app::models::{AuditLog, Membership, Role, User, Workspace};
use laravel::Application;
use laravel::mail;
use laravel::model::create;
use laravel::testing::prelude::*;

fn saas_app() -> Application {
    app::testing::configure()
        .with_envs([("SAAS_ENABLED", "true"), ("SES_REGIONS", "eu-west-1,us-east-1")])
        .create()
}

fn sign_up_form() -> serde_json::Value {
    json!({ "name": "Ada Lovelace", "email": "Ada@Example.com", "password": "correct horse battery" })
}

#[laravel::test(app = saas_app)]
async fn people_sign_up_and_confirm_their_email(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();

    app.post("/register")
        .form(sign_up_form())
        .await
        .assert_redirect_to("/verify-email");

    let user = User::first_where(User::email.eq("ada@example.com")).await?.unwrap();
    assert!(user.email_verified_at.is_none());
    assert!(user.platform_role.is_none());

    let emails = mail.queued::<VerifyEmail>();
    assert!(emails[0].has_to(&user.email));
    let url = emails[0].mailable().url.clone();

    app.get("/verify-email")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("auth/VerifyEmail");
    app.get(url).acting_as(&user).await.assert_redirect_to("/");

    let user = User::find_or_fail(user.id).await?;
    assert!(user.email_verified_at.is_some());
    assert!(
        AuditLog::first_where(AuditLog::action.eq("user.signed_up"))
            .await?
            .is_some()
    );

    Ok(())
}

#[laravel::test(app = saas_app)]
async fn an_email_signs_up_once(app: Application) -> laravel::Result<()> {
    create!(User::factory() { email: "ada@example.com" }).await?;

    app.post("/register")
        .json(sign_up_form())
        .await
        .assert_invalid(&["email"]);

    Ok(())
}

#[laravel::test(app = saas_app)]
async fn passwords_need_twelve_characters(app: Application) -> laravel::Result<()> {
    let mut form = sign_up_form();
    form["password"] = json!("short pass");

    app.post("/register").json(form).await.assert_invalid(&["password"]);
    assert_eq!(User::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn self_hosted_sesame_has_no_sign_up(app: Application) -> laravel::Result<()> {
    app.get("/register").await.assert_not_found();
    app.post("/register").json(sign_up_form()).await.assert_not_found();
    assert_eq!(User::query().count().await?, 0);

    Ok(())
}

#[laravel::test(app = saas_app)]
async fn a_new_workspace_waits_for_a_confirmed_email(app: Application) -> laravel::Result<()> {
    let user = User::factory().unverified().create().await?;

    app.get("/workspaces/create")
        .acting_as(&user)
        .await
        .assert_redirect_to("/verify-email");
    app.post("/workspaces")
        .acting_as(&user)
        .form([("name", "Acme"), ("home_region", "eu-west-1")])
        .await
        .assert_redirect_to("/verify-email");
    assert_eq!(Workspace::query().count().await?, 0);

    Ok(())
}

#[laravel::test(app = saas_app)]
async fn people_create_a_workspace_and_go_on_to_connect_aws(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.get("/")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("NoWorkspace");
    app.get("/workspaces/create")
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .equals("regions", json!(["eu-west-1", "us-east-1"]));

    app.post("/workspaces")
        .acting_as(&user)
        .form([("name", "Acme"), ("home_region", "us-east-1")])
        .await
        .assert_redirect_to("/w/acme/aws-connections/create");

    let workspace = Workspace::first_where(Workspace::slug.eq("acme")).await?.unwrap();
    assert_eq!(workspace.home_region, "us-east-1");
    assert_eq!(Membership::role_of(workspace.id, user.id).await?, Some(Role::Owner));

    app.post("/workspaces")
        .acting_as(&user)
        .form([("name", "Acme"), ("home_region", "us-east-1")])
        .await
        .assert_redirect();
    assert_eq!(Workspace::of_member(&user).count().await?, 2);

    Ok(())
}

#[laravel::test(app = saas_app)]
async fn the_home_region_is_one_sesame_sends_from(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.post("/workspaces")
        .acting_as(&user)
        .json(json!({ "name": "Acme", "home_region": "mars-north-1" }))
        .await
        .assert_invalid(&["home_region"]);

    Ok(())
}

#[laravel::test]
async fn self_hosted_sesame_creates_no_workspaces(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.get("/workspaces/create").acting_as(&user).await.assert_not_found();

    Ok(())
}
