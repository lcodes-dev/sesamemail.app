use app::http::handlers::{connection_regions, memberships, settings};
use app::mail::Invitation;
use app::models::{Membership, MembershipStatus, Role, User, Workspace};
use app::testing::{member, sending_region};
use app::workflows::ConnectAws;
use laravel::Application;
use laravel::mail;
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

fn multi_region_app() -> Application {
    app::testing::configure()
        .with_envs([("SES_REGIONS", "eu-west-1,us-east-1")])
        .create()
}

async fn teammate(workspace: &Workspace, role: Role) -> laravel::Result<(User, Membership)> {
    let user = User::factory().create().await?;
    let membership = Membership::factory()
        .role(role)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, workspace)
        .create()
        .await?;

    Ok((user, membership))
}

#[laravel::test]
async fn admins_invite_teammates_and_change_their_roles(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let (admin, workspace) = member(Role::Admin).await?;

    app.post(route!(memberships::store, &workspace)?)
        .acting_as(&admin)
        .json(json!({ "email": "Luca@Acme.io", "role": "developer" }))
        .await
        .assert_redirect_to(&route!(settings::show, &workspace)?);
    assert_eq!(mail.queued::<Invitation>().len(), 1);
    let invited = Membership::first_where(Membership::status.eq(MembershipStatus::Invited))
        .await?
        .unwrap();
    assert_eq!(invited.role, Role::Developer);

    app.patch(route!(memberships::update, &workspace, &invited)?)
        .acting_as(&admin)
        .json(json!({ "role": "campaign_manager" }))
        .await
        .assert_redirect();
    assert_eq!(Membership::find_or_fail(invited.id).await?.role, Role::CampaignManager);

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .component("settings/Show")
        .has_count("team", 2)
        .equals("team.1.email", "luca@acme.io")
        .equals("team.1.status", "invited")
        .equals("can_manage_team", true);

    app.delete(route!(memberships::destroy, &workspace, &invited)?)
        .acting_as(&admin)
        .await
        .assert_redirect();
    assert_eq!(workspace.memberships().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn nobody_is_invited_as_owner_and_the_owner_stays(app: Application) -> laravel::Result<()> {
    let _mail = mail::fake();
    let (admin, workspace) = member(Role::Admin).await?;
    let (_, owner) = teammate(&workspace, Role::Owner).await?;

    app.post(route!(memberships::store, &workspace)?)
        .acting_as(&admin)
        .json(json!({ "email": "boss@acme.io", "role": "owner" }))
        .await
        .assert_invalid(&["role"]);
    app.patch(route!(memberships::update, &workspace, &owner)?)
        .acting_as(&admin)
        .json(json!({ "role": "developer" }))
        .await
        .assert_invalid(&["role"]);
    app.delete(route!(memberships::destroy, &workspace, &owner)?)
        .acting_as(&admin)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn developers_see_the_team_but_cannot_change_it(app: Application) -> laravel::Result<()> {
    let (developer, workspace) = member(Role::Developer).await?;
    let (_, manager) = teammate(&workspace, Role::CampaignManager).await?;

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .has_count("team", 2)
        .equals("can_manage_team", false)
        .equals("can_manage_aws", false);
    app.post(route!(memberships::store, &workspace)?)
        .acting_as(&developer)
        .json(json!({ "email": "luca@acme.io", "role": "developer" }))
        .await
        .assert_forbidden();
    app.delete(route!(memberships::destroy, &workspace, &manager)?)
        .acting_as(&developer)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test(app = multi_region_app)]
async fn owners_enable_another_region(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (owner, workspace) = member(Role::Owner).await?;
    sending_region(&workspace, "us-east-1").await?;

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("available", json!(["eu-west-1"]));

    app.post(route!(connection_regions::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "region": "us-east-1" }))
        .await
        .assert_invalid(&["region"]);
    app.get(route!(settings::aws::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("available", json!(["eu-west-1"]));
    app.post(route!(connection_regions::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "region": "eu-west-1" }))
        .await
        .assert_redirect();

    workflows.assert_started_where::<ConnectAws>(|run| !run.discover && run.regions == ["us-east-1", "eu-west-1"]);

    Ok(())
}

#[laravel::test(app = multi_region_app)]
async fn developers_cannot_enable_regions(app: Application) -> laravel::Result<()> {
    let (developer, workspace) = member(Role::Developer).await?;
    sending_region(&workspace, "us-east-1").await?;

    app.post(route!(connection_regions::store, &workspace)?)
        .acting_as(&developer)
        .json(json!({ "region": "eu-west-1" }))
        .await
        .assert_forbidden();

    Ok(())
}
