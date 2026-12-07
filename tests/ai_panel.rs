use app::http::handlers::{developers, templates};
use app::models::{McpCall, Membership, OauthClient, PersonalAccessToken, Role, User};
use app::testing::member;
use laravel::model::create;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_panel_shows_how_to_connect_until_an_app_is(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.get(route!(templates::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("ai.connected", serde_json::Value::Null)
        .equals("ai.reachable", false)
        .has("ai.mcp_url")
        .has_count("ai.activity", 0);

    Ok(())
}

#[laravel::test]
async fn once_connected_the_panel_names_the_app_and_its_recent_calls(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let (_, elsewhere) = member(Role::Developer).await?;
    let client = create!(OauthClient {
        client_id: "ssm_client_claude",
        name: "Claude",
        redirect_uris: laravel::db::Json(vec!["https://claude.ai/api/mcp/auth_callback".to_owned()]),
    })
    .await?;
    PersonalAccessToken::connect(user.id, &client, workspace.id).await?;
    let token = PersonalAccessToken::query().first_or_fail().await?;
    McpCall::record(&token, Some(&workspace), "update_template", "welcome → v2").await?;
    McpCall::record(&token, Some(&elsewhere), "list_templates", "3 templates").await?;

    app.get(route!(developers::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("ai.connected", "Claude")
        .has_count("ai.activity", 1)
        .equals("ai.activity.0.tool", "update_template")
        .equals("ai.activity.0.summary", "welcome → v2")
        .has_count("connections", 1)
        .equals("connections.0.name", "Claude")
        .equals("connections.0.connected_by", user.name.as_str())
        .equals("connections.0.mine", true)
        .equals("connections.0.can_write", true);

    Ok(())
}

#[laravel::test]
async fn teammates_see_who_connected_an_app(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let teammate = User::factory().create().await?;
    Membership::factory()
        .role(Role::CampaignManager)
        .for_(Membership::user, &teammate)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;
    let client = create!(OauthClient {
        client_id: "ssm_client_codex",
        name: "Codex",
        redirect_uris: laravel::db::Json(vec!["http://127.0.0.1/callback".to_owned()]),
    })
    .await?;
    PersonalAccessToken::connect(user.id, &client, workspace.id).await?;

    app.get(route!(developers::show, &workspace)?)
        .acting_as(&teammate)
        .await
        .assert_inertia()
        .equals("ai.connected", serde_json::Value::Null)
        .has_count("connections", 1)
        .equals("connections.0.connected_by", user.name.as_str())
        .equals("connections.0.mine", false);

    Ok(())
}
