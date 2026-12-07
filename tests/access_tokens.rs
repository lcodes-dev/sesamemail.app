use app::http::handlers::{access_tokens, developers};
use app::models::{Ability, PersonalAccessToken, Role};
use app::testing::member;
use laravel::model::update;
use laravel::testing::prelude::*;
use laravel::time::SignedDuration;
use serde_json::json;

#[laravel::test]
async fn editors_create_workspace_tokens_shown_once(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(access_tokens::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Claude Code", "this_workspace_only": true, "can_edit": true }))
        .follow_redirects()
        .await
        .assert_inertia()
        .component("developers/Show")
        .has_flash("access_token")
        .has_count("tokens", 1);

    let token = user.personal_access_tokens().first_or_fail().await?;
    assert_eq!(token.workspace_id, Some(workspace.id));
    assert!(token.can(Ability::TemplatesRead) && token.can(Ability::TemplatesWrite));

    Ok(())
}

#[laravel::test]
async fn support_staff_only_get_read_tokens(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;

    app.post(route!(access_tokens::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Peek", "this_workspace_only": false, "can_edit": true }))
        .await
        .assert_forbidden();
    app.post(route!(access_tokens::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Peek", "this_workspace_only": false, "can_edit": false }))
        .await
        .assert_redirect();

    let token = user.personal_access_tokens().first_or_fail().await?;
    assert_eq!(token.workspace_id, None);
    assert_eq!(token.abilities.0, vec![Ability::TemplatesRead]);

    Ok(())
}

#[laravel::test]
async fn a_token_is_found_until_it_expires_or_is_revoked(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (mut token, plaintext) = PersonalAccessToken::issue(&user, "CLI", None, vec![Ability::TemplatesRead]).await?;

    assert_eq!(
        PersonalAccessToken::active(&plaintext).await?.map(|found| found.id),
        Some(token.id)
    );
    assert!(PersonalAccessToken::active("ssm_pat_wrong_secret").await?.is_none());

    update!(token {
        expires_at: Some(laravel::now().timestamp() + SignedDuration::from_mins(1))
    })
    .await?;
    app.travel(SignedDuration::from_mins(2));
    assert!(PersonalAccessToken::active(&plaintext).await?.is_none());

    let (other, plaintext) = PersonalAccessToken::issue(&user, "CI", None, vec![Ability::TemplatesRead]).await?;
    app.delete(route!(access_tokens::destroy, &workspace, &other)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(PersonalAccessToken::active(&plaintext).await?.is_none());

    Ok(())
}

#[laravel::test]
async fn other_peoples_tokens_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (someone, _) = member(Role::Owner).await?;
    let (theirs, _) = PersonalAccessToken::issue(&someone, "Theirs", None, vec![Ability::TemplatesRead]).await?;

    app.delete(route!(access_tokens::destroy, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();
    app.get(route!(developers::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("tokens", 0);

    Ok(())
}

#[laravel::test]
async fn the_old_tokens_and_ai_apps_pages_redirect_to_developers(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let developers = route!(developers::show, &workspace)?;

    for path in ["access-tokens", "ai-connections"] {
        app.get(format!("/w/{}/{path}", workspace.slug))
            .acting_as(&user)
            .await
            .assert_redirect_to(&developers);
    }

    Ok(())
}
