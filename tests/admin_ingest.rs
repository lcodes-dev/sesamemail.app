use app::models::{PlatformRole, Role};
use app::testing::{member, sending_region};
use laravel::model::update;
use laravel::testing::prelude::*;

#[laravel::test]
async fn platform_admins_see_every_regions_ingest(app: Application) -> laravel::Result<()> {
    let (mut admin, workspace) = member(Role::Owner).await?;
    sending_region(&workspace, "eu-west-1").await?;
    update!(admin {
        platform_role: Some(PlatformRole::Owner)
    })
    .await?;
    let (member, _) = member(Role::Owner).await?;

    app.get("/admin/ingest")
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("admin/Ingest")
        .has_count("regions", 1)
        .equals("regions.0.backlog", 0)
        .equals("regions.0.dead_letters", 0);
    app.get("/admin/ingest").acting_as(&member).await.assert_not_found();

    Ok(())
}
