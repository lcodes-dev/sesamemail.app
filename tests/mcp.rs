use app::actions::templates::{self, Draft};
use app::models::{Ability, McpCall, PersonalAccessToken, Role, Template, TemplateKind, VersionSource, Workspace};
use app::testing::member;
use laravel::model::create;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

async fn issue(role: Role, abilities: Vec<Ability>, restricted: bool) -> laravel::Result<(Workspace, String)> {
    let (user, workspace) = member(role).await?;
    let (_, plaintext) =
        PersonalAccessToken::issue(&user, "Claude", restricted.then_some(&workspace), abilities).await?;

    Ok((workspace, plaintext))
}

async fn call(app: &Application, token: &str, tool: &str, arguments: Value) -> Value {
    rpc(
        app,
        token,
        "tools/call",
        json!({ "name": tool, "arguments": arguments }),
    )
    .await
}

async fn rpc(app: &Application, token: &str, method: &str, params: Value) -> Value {
    app.post("/mcp")
        .token(token)
        .json(json!({ "jsonrpc": "2.0", "id": 1, "method": method, "params": params }))
        .header("accept", "application/json, text/event-stream")
        .await
        .assert_ok()
        .json()["result"]
        .clone()
}

async fn welcome(workspace: &Workspace) -> laravel::Result<Template> {
    let mut template = create!(Template {
        workspace_id: workspace.id,
        name: "Welcome",
        slug: "welcome",
        kind: TemplateKind::Marketing,
    })
    .await?;
    let draft = Draft {
        subject: "Hi {{ first_name }}".into(),
        html: "<p>Hello</p>".into(),
        text: None,
        note: None,
    };
    templates::save(&mut template, draft, None).await?;

    Ok(template)
}

#[laravel::test]
async fn requests_without_a_valid_token_are_unauthenticated(app: Application) -> laravel::Result<()> {
    app.post("/mcp").json(json!({})).await.assert_unauthorized();
    app.post("/mcp")
        .token("ssm_pat_nope_nope")
        .json(json!({}))
        .await
        .assert_unauthorized();

    Ok(())
}

#[laravel::test]
async fn the_server_lists_its_tools(app: Application) -> laravel::Result<()> {
    let (_, token) = issue(Role::Developer, vec![Ability::TemplatesRead], true).await?;

    let tools = rpc(&app, &token, "tools/list", json!({})).await;
    let mut names: Vec<_> = tools["tools"]
        .as_array()
        .unwrap()
        .iter()
        .map(|tool| tool["name"].as_str().unwrap().to_owned())
        .collect();
    names.sort();
    // Nothing an AI harness can call approves a version or sends mail.
    assert_eq!(
        names,
        [
            "create_template",
            "get_preview_url",
            "get_template",
            "lint_template",
            "list_assets",
            "list_templates",
            "list_variables",
            "list_workspaces",
            "render_preview",
            "update_template",
            "upload_asset",
        ]
    );

    Ok(())
}

#[laravel::test]
async fn the_read_tools_see_the_tokens_workspace(app: Application) -> laravel::Result<()> {
    let (workspace, token) = issue(Role::Developer, vec![Ability::TemplatesRead], true).await?;
    welcome(&workspace).await?;

    let workspaces = call(&app, &token, "list_workspaces", json!({})).await;
    assert_eq!(workspaces["structuredContent"]["workspaces"][0]["slug"], workspace.slug);

    let list = call(&app, &token, "list_templates", json!({})).await;
    assert_eq!(list["structuredContent"]["templates"][0]["slug"], "welcome");
    assert_eq!(list["structuredContent"]["templates"][0]["draft_version"], 1);

    let template = call(&app, &token, "get_template", json!({ "template": "welcome" })).await;
    assert_eq!(template["structuredContent"]["draft"]["subject"], "Hi {{ first_name }}");
    assert_eq!(template["structuredContent"]["approved"], Value::Null);

    let variables = call(&app, &token, "list_variables", json!({})).await;
    assert_eq!(variables["structuredContent"]["built_in"][0], "email");

    let assets = call(&app, &token, "list_assets", json!({})).await;
    assert_eq!(assets["structuredContent"]["assets"], json!([]));

    assert_eq!(workspace.mcp_calls().count().await?, 4);
    assert_eq!(McpCall::query().count().await?, 5);

    Ok(())
}

#[laravel::test]
async fn tokens_never_reach_other_workspaces(app: Application) -> laravel::Result<()> {
    let (_, token) = issue(Role::Owner, vec![Ability::TemplatesRead], true).await?;
    let (_, other) = member(Role::Owner).await?;
    welcome(&other).await?;

    let refused = call(&app, &token, "list_templates", json!({ "workspace": other.slug })).await;
    assert_eq!(refused["isError"], true);

    let (_, unrestricted) = issue(Role::Owner, vec![Ability::TemplatesRead], false).await?;
    let refused = call(
        &app,
        &unrestricted,
        "list_templates",
        json!({ "workspace": other.slug }),
    )
    .await;
    assert_eq!(refused["isError"], true);
    let unnamed = call(&app, &unrestricted, "list_templates", json!({})).await;
    assert_eq!(unnamed["isError"], true);

    Ok(())
}

const EDIT: [Ability; 2] = [Ability::TemplatesRead, Ability::TemplatesWrite];

#[laravel::test]
async fn every_save_over_mcp_is_a_new_version(app: Application) -> laravel::Result<()> {
    let (workspace, token) = issue(Role::CampaignManager, EDIT.to_vec(), true).await?;

    let created = call(
        &app,
        &token,
        "create_template",
        json!({ "name": "Spring sale", "kind": "marketing", "subject": "Hi", "html": "<p>Sale</p>" }),
    )
    .await;
    assert_eq!(created["structuredContent"]["version"], 1);
    assert_eq!(created["structuredContent"]["lint"][0]["level"], "error");

    let updated = call(
        &app,
        &token,
        "update_template",
        json!({
            "template": "spring-sale",
            "subject": "Hi {{ first_name }}",
            "html": "<p>Sale</p><a href=\"{{ unsubscribe_url }}\">Unsubscribe</a>",
            "note": "Add the unsubscribe link",
        }),
    )
    .await;
    assert_eq!(updated["structuredContent"]["version"], 2);
    assert_eq!(updated["structuredContent"]["lint"], json!([]));
    assert!(
        updated["structuredContent"]["preview_url"]
            .as_str()
            .unwrap()
            .contains("/templates/")
    );

    let template = workspace.templates().first_or_fail().await?;
    let draft = templates::current_draft(&template).await?.unwrap();
    assert_eq!((draft.number, draft.source), (2, VersionSource::Mcp));
    assert!(draft.created_by_token.is_some());
    assert_eq!(draft.note.as_deref(), Some("Add the unsubscribe link"));
    assert_eq!(template.approved_version_id, None);

    let preview = call(&app, &token, "render_preview", json!({ "template": "spring-sale" })).await;
    assert_eq!(preview["structuredContent"]["subject"], "Hi Ana");

    let lint = call(
        &app,
        &token,
        "lint_template",
        json!({ "template": "spring-sale", "subject": "Hi", "html": "<p>No link</p>" }),
    )
    .await;
    assert_eq!(lint["structuredContent"]["issues"][0]["level"], "error");

    Ok(())
}

#[laravel::test]
async fn images_upload_once_and_only_as_images(app: Application) -> laravel::Result<()> {
    let (workspace, token) = issue(Role::Developer, EDIT.to_vec(), true).await?;
    // A 1×1 transparent PNG.
    let png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=";

    for _ in 0..2 {
        let uploaded = call(
            &app,
            &token,
            "upload_asset",
            json!({ "filename": "dot.png", "data": png }),
        )
        .await;
        assert!(uploaded["structuredContent"]["url"].as_str().unwrap().ends_with(".png"));
    }
    assert_eq!(workspace.template_assets().count().await?, 1);

    let refused = call(
        &app,
        &token,
        "upload_asset",
        json!({ "filename": "x.png", "data": "aGVsbG8=" }),
    )
    .await;
    assert_eq!(refused["isError"], true);

    Ok(())
}

#[laravel::test]
async fn read_tokens_and_support_staff_cannot_change_templates(app: Application) -> laravel::Result<()> {
    let new = json!({ "name": "Nope", "kind": "marketing", "subject": "Hi", "html": "<p>Hi</p>" });

    let (_, read_only) = issue(Role::Developer, vec![Ability::TemplatesRead], true).await?;
    assert_eq!(
        call(&app, &read_only, "create_template", new.clone()).await["isError"],
        true
    );

    let (_, viewer) = issue(Role::Viewer, EDIT.to_vec(), true).await?;
    assert_eq!(call(&app, &viewer, "create_template", new).await["isError"], true);

    assert_eq!(Template::query().count().await?, 0);

    Ok(())
}
