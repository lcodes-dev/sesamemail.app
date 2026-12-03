use app::http::handlers::suppressions;
use app::models::{Role, Suppression, SuppressionReason};
use app::testing::member;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn developers_suppress_and_release_addresses(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(suppressions::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "email": "Someone@Example.com" }))
        .await
        .assert_redirect();
    let suppression = workspace.suppressions().first_or_fail().await?;
    assert_eq!(suppression.email, "someone@example.com");
    assert_eq!(suppression.reason, SuppressionReason::Manual);

    app.delete(route!(suppressions::destroy, &workspace, &suppression)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(!workspace.suppressions().exists().await?);

    Ok(())
}

#[laravel::test]
async fn viewers_only_look(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;
    Suppression::add(workspace.id, "gone@example.com", SuppressionReason::Bounce, "ses", None).await?;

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
