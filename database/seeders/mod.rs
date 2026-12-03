use laravel::db::seeder;
use laravel::model::create;

use crate::models::{Membership, PlatformRole, User, Workspace};

/// A platform owner `test@example.com` / `password` who belongs to every workspace, for trying the app locally.
#[seeder(default, without_events)]
pub async fn database() -> laravel::Result<()> {
    let user = User::first_or_create(
        User::email.eq("test@example.com"),
        create!(User::factory() {
            name: "Test User",
            email: "test@example.com",
            platform_role: Some(PlatformRole::Owner),
        }),
    )
    .await?;

    if Workspace::query().count().await? == 0 {
        create!(Workspace::factory() { name: "Acme", slug: "acme" }).await?;
    }

    for workspace in Workspace::all().await? {
        Membership::first_or_create(
            Membership::workspace_id.eq(workspace.id) & Membership::user_id.eq(user.id),
            create!(Membership::factory() {
                workspace_id: workspace.id,
                user_id: user.id,
            }),
        )
        .await?;
    }

    Ok(())
}
