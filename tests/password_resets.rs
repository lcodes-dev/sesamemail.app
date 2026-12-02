use app::mail::ResetPassword;
use app::models::User;
use laravel::Application;
use laravel::mail;
use laravel::testing::prelude::*;

#[laravel::test]
async fn users_reset_a_forgotten_password(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let user = User::factory().create().await?;

    app.post("/forgot-password")
        .form([("email", user.email.as_str())])
        .await
        .assert_redirect();

    let emails = mail.queued::<ResetPassword>();
    assert!(emails[0].has_to(&user.email));
    let url = emails[0].mailable().url.clone();
    let token = url
        .split("/reset-password/")
        .nth(1)
        .unwrap()
        .split('?')
        .next()
        .unwrap()
        .to_owned();

    app.get(url).await.assert_ok().assert_inertia().equals("expired", false);

    app.post("/reset-password")
        .form([
            ("token", token.as_str()),
            ("email", user.email.as_str()),
            ("password", "a new password"),
            ("password_confirmation", "a new password"),
        ])
        .await
        .assert_redirect_to("/")
        .assert_authenticated_as(&user);

    app.post("/login")
        .json(json!({ "email": user.email, "password": "a new password" }))
        .await
        .assert_redirect();

    Ok(())
}

#[laravel::test]
async fn unknown_emails_get_the_same_answer(app: Application) {
    let mail = mail::fake();

    app.post("/forgot-password")
        .form([("email", "nobody@example.com")])
        .await
        .assert_redirect();

    mail.assert_queued_times::<ResetPassword>(0);
}

#[laravel::test]
async fn the_reset_link_command_prints_a_link_that_works_once(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    let output = app.command(&format!("user:reset-link {}", user.email)).await;
    output.assert_exit_code(0);
    let link = output.output().trim().to_owned();

    app.get(&link)
        .await
        .assert_ok()
        .assert_inertia()
        .equals("expired", false)
        .equals("email", user.email.as_str());

    let form = [
        ("password", "a new password"),
        ("password_confirmation", "a new password"),
    ];
    app.post(&link)
        .form(form)
        .await
        .assert_redirect_to("/")
        .assert_authenticated_as(&user);
    app.post(&link).form(form).await.assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn the_reset_link_command_reports_unknown_users(app: Application) {
    app.command("user:reset-link nobody@example.com")
        .await
        .assert_exit_code(1);
}
