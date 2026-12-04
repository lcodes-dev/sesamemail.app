use app::models::{Membership, User, Workspace};
use app::seeders;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_test_user_can_open_every_workspace(app: Application) -> laravel::Result<()> {
    let existing = Workspace::factory().create().await?;

    app.seed(seeders::database).await;

    let user = User::query()
        .filter(User::email.eq("test@example.com"))
        .first_or_fail()
        .await?;
    assert!(Membership::role_of(existing.id, user.id).await?.is_some());

    Ok(())
}
