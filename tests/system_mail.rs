use app::mail::ResetPassword;
use app::models::{IdentityKind, IdentityStatus, Role};
use app::services::aws::FakeAws;
use app::testing::{identity, member, sending_region};
use laravel::Application;
use laravel::mail;
use laravel::model::update;

fn with_system_mail() -> Application {
    app::testing::configure()
        .with_env("SYSTEM_MAIL_FROM", "noreply@acme.io")
        .create()
}

fn reset(name: &str) -> ResetPassword {
    ResetPassword {
        name: name.to_owned(),
        url: "https://sesame.test/reset".to_owned(),
    }
}

#[laravel::test(app = with_system_mail)]
async fn system_mail_goes_through_ses_from_a_verified_sender(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;

    mail::to(&user).send(reset(&user.name)).await?;

    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 1);

    Ok(())
}

#[laravel::test(app = with_system_mail)]
async fn system_mail_fails_without_a_verified_sender(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    sending_region(&workspace, "eu-west-1").await?;

    assert!(mail::to(&user).send(reset(&user.name)).await.is_err());
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 0);

    Ok(())
}
