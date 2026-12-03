use app::http::handlers::api_keys;
use app::models::{ApiKey, Role, Scope};
use app::testing::member;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn developers_create_send_only_keys_shown_once(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(api_keys::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Billing service" }))
        .follow_redirects()
        .await
        .assert_inertia()
        .component("api_keys/Index")
        .has_flash("api_key")
        .has_count("keys", 1);

    let key = workspace.api_keys().first_or_fail().await?;
    assert_eq!(key.scope, Scope::Send);
    assert_eq!(key.key_hash.len(), 64);

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_create_keys(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;

    app.post(route!(api_keys::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Billing service" }))
        .await
        .assert_forbidden();

    assert!(!workspace.api_keys().exists().await?);

    Ok(())
}

#[laravel::test]
async fn a_key_is_found_by_its_plaintext_until_it_is_revoked(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (key, plaintext) = ApiKey::issue(&workspace, "App", Scope::Full, &user).await?;

    assert_eq!(ApiKey::active(&plaintext).await?.map(|found| found.id), Some(key.id));
    assert!(ApiKey::active("ssm_live_wrong_secret").await?.is_none());

    app.delete(route!(api_keys::destroy, &workspace, &key)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    assert!(ApiKey::active(&plaintext).await?.is_none());

    Ok(())
}

#[laravel::test]
async fn other_workspaces_keys_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (owner, other) = member(Role::Owner).await?;
    let (theirs, _) = ApiKey::issue(&other, "Theirs", Scope::Send, &owner).await?;

    app.delete(route!(api_keys::destroy, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}
