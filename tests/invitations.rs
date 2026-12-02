use app::actions::invitations;
use app::mail::Invitation;
use app::models::{Membership, MembershipStatus, Role, User, Workspace};
use laravel::Application;
use laravel::mail;
use laravel::model::update;
use laravel::testing::prelude::*;

async fn invite(email: &str) -> laravel::Result<(Workspace, String)> {
    let mail = mail::fake();
    let workspace = Workspace::factory().create().await?;
    let inviter = User::factory().create().await?;

    invitations::send(&workspace, email, Role::Developer, &inviter).await?;

    let url = mail.queued::<Invitation>()[0].mailable().url.clone();

    Ok((workspace, url))
}

#[laravel::test]
async fn new_people_finish_their_account_when_accepting(app: Application) -> laravel::Result<()> {
    let (workspace, url) = invite("New.Person@example.com").await?;

    app.get(&url)
        .await
        .assert_ok()
        .assert_inertia()
        .component("Invitation")
        .equals("email", "new.person@example.com")
        .equals("new_account", true);

    app.post(&url)
        .form([
            ("name", "New Person"),
            ("password", "correct horse battery"),
            ("password_confirmation", "correct horse battery"),
        ])
        .await
        .assert_redirect_to(format!("/w/{}", workspace.slug));

    let user = User::first_where(User::email.eq("new.person@example.com"))
        .await?
        .unwrap();
    assert_eq!(user.name, "New Person");
    assert!(user.email_verified_at.is_some());
    let membership = Membership::active(workspace.id, user.id).await?.unwrap();
    assert_eq!(membership.role, Role::Developer);

    app.get(&url).await.assert_not_found();

    Ok(())
}

#[laravel::test]
async fn existing_users_accept_with_their_password(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let (workspace, url) = invite(&user.email).await?;

    app.get(&url).await.assert_inertia().equals("new_account", false);

    app.post(&url)
        .json(json!({ "password": "wrong" }))
        .await
        .assert_invalid(&["email"]);

    app.post(&url)
        .form([("password", "password")])
        .await
        .assert_redirect_to(format!("/w/{}", workspace.slug))
        .assert_authenticated_as(&user);

    assert!(Membership::active(workspace.id, user.id).await?.is_some());

    Ok(())
}

#[laravel::test]
async fn invitations_expire_after_a_week(app: Application) -> laravel::Result<()> {
    let (_, url) = invite("late@example.com").await?;

    let mut membership = Membership::first_where(Membership::status.eq(MembershipStatus::Invited))
        .await?
        .unwrap();
    update!(membership {
        invited_at: laravel::now() - 8.days()
    })
    .await?;

    app.get(&url).await.assert_not_found();

    Ok(())
}

#[laravel::test]
async fn unknown_tokens_are_not_found(app: Application) {
    app.get("/invitations/not-a-token").await.assert_not_found();
}
