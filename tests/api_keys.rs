use app::http::handlers::{api_keys, developers};
use app::models::{ApiKey, Role};
use app::testing::member;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn developers_create_keys_shown_once(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(api_keys::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Billing service" }))
        .follow_redirects()
        .await
        .assert_inertia()
        .component("developers/Show")
        .has_flash("api_key")
        .has_count("keys", 1)
        .equals("keys.0.name", "Billing service");

    let key = workspace.api_keys().first_or_fail().await?;
    assert_eq!(key.key_hash.len(), 64);

    Ok(())
}

#[laravel::test]
async fn campaign_managers_cannot_create_keys(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;

    app.post(route!(api_keys::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Billing service" }))
        .await
        .assert_forbidden();

    assert!(!workspace.api_keys().exists().await?);

    Ok(())
}

#[laravel::test]
async fn a_revoked_key_gets_401s(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (key, plaintext) = ApiKey::issue(&workspace, "App", &user).await?;

    assert_eq!(ApiKey::active(&plaintext).await?.map(|found| found.id), Some(key.id));
    assert!(ApiKey::active("ssm_live_wrong_secret").await?.is_none());
    app.get("/v1/messages").token(&plaintext).await.assert_ok();

    app.delete(route!(api_keys::destroy, &workspace, &key)?)
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(developers::show, &workspace)?);

    assert!(ApiKey::active(&plaintext).await?.is_none());
    app.get("/v1/messages").token(&plaintext).await.assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn other_workspaces_keys_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (owner, other) = member(Role::Owner).await?;
    let (theirs, _) = ApiKey::issue(&other, "Theirs", &owner).await?;

    app.delete(route!(api_keys::destroy, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}
