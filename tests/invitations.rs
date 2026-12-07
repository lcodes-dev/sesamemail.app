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
    let inviter = User::factory()
        .state(|user, _| user.name("Giulia Rossi"))
        .create()
        .await?;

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
        .equals("role", "developer")
        .equals("inviter", "Giulia Rossi")
        .has("expires_at")
        .equals("new_account", true);

    app.post(&url)
        .form([("name", "New Person"), ("password", "too short")])
        .await
        .assert_invalid(&["password"]);
    app.post(&url)
        .form([("name", "New Person"), ("password", "correct horse battery")])
        .await
        .assert_redirect_to(format!("/w/{}", workspace.slug));

    let user = User::first_where(User::email.eq("new.person@example.com"))
        .await?
        .unwrap();
    assert_eq!(user.name, "New Person");
    assert!(user.email_verified_at.is_some());
    assert_eq!(Membership::role_of(workspace.id, user.id).await?, Some(Role::Developer));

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

    assert!(Membership::role_of(workspace.id, user.id).await?.is_some());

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

#[laravel::test]
async fn expired_invitations_can_be_sent_again(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let (workspace, _) = invite("late@example.com").await?;
    let mut membership = Membership::first_where(Membership::status.eq(MembershipStatus::Invited))
        .await?
        .unwrap();
    update!(membership {
        invited_at: laravel::now() - 8.days()
    })
    .await?;

    let inviter = User::factory().create().await?;
    invitations::send(&workspace, "late@example.com", Role::CampaignManager, &inviter).await?;

    let url = mail.queued::<Invitation>()[0].mailable().url.clone();
    app.get(&url).await.assert_ok();
    assert_eq!(Membership::query().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn members_cannot_be_invited_again(_app: Application) -> laravel::Result<()> {
    let membership = Membership::factory().create().await?;
    let workspace = Workspace::find_or_fail(membership.workspace_id).await?;
    let user = User::find_or_fail(membership.user_id).await?;

    let error = invitations::send(&workspace, &user.email, Role::CampaignManager, &user)
        .await
        .unwrap_err();
    assert_eq!(error.status(), 422);

    Ok(())
}
