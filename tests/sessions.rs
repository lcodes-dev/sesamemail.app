use app::models::User;
use laravel::Application;
use laravel::testing::prelude::*;

#[laravel::test]
async fn users_log_in_with_their_password(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.post("/login")
        .form([("email", user.email.to_uppercase().as_str()), ("password", "password")])
        .await
        .assert_redirect_to("/")
        .assert_authenticated_as(&user);

    Ok(())
}

#[laravel::test]
async fn a_wrong_password_is_refused(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.post("/login")
        .json(json!({ "email": user.email, "password": "nope" }))
        .await
        .assert_invalid(&["email"])
        .assert_guest();

    Ok(())
}

#[laravel::test]
async fn failed_logins_are_throttled_per_account(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let other = User::factory().create().await?;

    for _ in 0..5 {
        app.post("/login")
            .json(json!({ "email": user.email, "password": "nope" }))
            .await;
    }

    app.post("/login")
        .json(json!({ "email": user.email, "password": "password" }))
        .await
        .assert_status(429)
        .assert_guest();

    app.post("/login")
        .json(json!({ "email": other.email, "password": "password" }))
        .await
        .assert_redirect();

    Ok(())
}

#[laravel::test]
async fn the_login_page_leads_to_setup_on_a_fresh_install(app: Application) -> laravel::Result<()> {
    app.get("/login").await.assert_redirect_to("/setup");

    User::factory().create().await?;
    app.get("/login")
        .await
        .assert_ok()
        .assert_inertia()
        .component("auth/Login");

    Ok(())
}

#[laravel::test]
async fn guests_are_sent_to_log_in(app: Application) {
    app.get("/").await.assert_redirect_to("/login");
}

#[laravel::test]
async fn users_log_out(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    app.delete("/logout")
        .acting_as(&user)
        .await
        .assert_redirect_to("/login")
        .assert_guest();

    Ok(())
}
