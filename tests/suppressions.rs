use app::http::handlers::suppressions;
use app::models::{Origin, Role, Suppression, SuppressionReason};
use app::testing::member;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn campaign_managers_suppress_and_release_addresses(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;

    app.post(route!(suppressions::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "email": "Someone@Example.com", "note": "Asked not to be emailed" }))
        .await
        .assert_redirect();
    let suppression = workspace.suppressions().first_or_fail().await?;
    assert_eq!(suppression.email, "someone@example.com");
    assert_eq!(suppression.reason, SuppressionReason::Manual);
    app.get(route!(suppressions::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("tabs.suppressed", 1)
        .first("suppressions", |row| {
            row.equals("added_by", user.name.as_str())
                .equals("note", "Asked not to be emailed")
                .etc()
        });

    app.delete(route!(suppressions::destroy, &workspace, &suppression)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(!workspace.suppressions().exists().await?);

    Ok(())
}

#[laravel::test]
async fn developers_only_look(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    Suppression::add(
        workspace.id,
        "gone@example.com",
        SuppressionReason::Bounce,
        "ses",
        Origin::default(),
    )
    .await?;

    app.get(route!(suppressions::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("suppressions/Index")
        .has_count("suppressions", 1)
        .equals("can_manage", false);
    app.post(route!(suppressions::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "email": "a@example.com" }))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn an_address_is_needed_to_suppress(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.post(route!(suppressions::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "email": "" }))
        .await
        .assert_unprocessable()
        .assert_json_path("errors.email.0", "Enter the address to suppress.");

    Ok(())
}
