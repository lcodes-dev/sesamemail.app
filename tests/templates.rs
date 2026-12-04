use app::actions::templates::{self, Draft};
use app::http::handlers::{template_assets, templates as template_pages, templates::approvals};
use app::models::{
    ApiKey, LintLevel, Role, Scope, Template, TemplateKind, TemplateVersion, TransientPayload, VersionSource, Workspace,
};
use app::testing::{member, verified_domain};
use laravel::http::client::Attachment;
use laravel::model::create;
use laravel::testing::prelude::*;
use laravel::{queue, storage};
use serde::Deserialize;
use serde_json::{Map, Value, json};

#[derive(Deserialize)]
struct Case {
    case: String,
    subject: String,
    html: String,
    text: Option<String>,
    vars: Map<String, Value>,
    expected: Option<Expected>,
    #[serde(default)]
    error: bool,
}

#[derive(Deserialize)]
struct Expected {
    subject: String,
    html: String,
    text: Option<String>,
}

async fn template(
    workspace: &Workspace,
    kind: TemplateKind,
    html: &str,
) -> laravel::Result<(Template, TemplateVersion)> {
    let mut template = create!(Template {
        workspace_id: workspace.id,
        name: "Welcome",
        slug: "welcome",
        kind,
    })
    .await?;
    let draft = Draft {
        subject: "Hi {{ first_name }}".into(),
        html: html.into(),
        text: None,
        note: None,
    };
    let version = templates::save(&mut template, draft, VersionSource::Ui, None).await?;

    Ok((template, version))
}

#[laravel::test]
async fn templates_render_the_shared_fixtures(_app: Application) -> laravel::Result<()> {
    let cases: Vec<Case> = serde_json::from_str(&std::fs::read_to_string("tests/fixtures/templates.json")?)?;

    for case in cases {
        let rendered = templates::render_parts(&case.subject, &case.html, case.text.as_deref(), &case.vars);
        match (rendered, case.expected) {
            (Err(_), None) if case.error => {}
            (Ok(rendered), Some(expected)) => {
                assert_eq!(rendered.subject, expected.subject, "{}", case.case);
                assert_eq!(rendered.html, expected.html, "{}", case.case);
                assert_eq!(rendered.text, expected.text, "{}", case.case);
            }
            (rendered, _) => panic!("{}: {rendered:?}", case.case),
        }
    }

    Ok(())
}

#[laravel::test]
async fn every_save_is_a_new_version_and_unchanged_saves_are_not(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(template_pages::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Spring sale", "kind": "marketing" }))
        .await
        .assert_redirect();
    let template = workspace.templates().first_or_fail().await?;
    assert_eq!(template.slug, "spring-sale");
    let first = templates::current_draft(&template).await?.unwrap();
    assert_eq!((first.number, first.created_by_user), (1, Some(user.id)));
    assert!(first.lint.0.is_empty(), "{:?}", first.lint.0);

    let save = json!({ "subject": "Sale!", "html": "<p>{{ first_name }}</p><a href=\"{{ unsubscribe_url }}\">Leave</a>", "note": "shorter" });
    for _ in 0..2 {
        app.put(route!(template_pages::update, &workspace, &template)?)
            .acting_as(&user)
            .json(save.clone())
            .await
            .assert_redirect();
    }

    let numbers = template.versions().pluck(TemplateVersion::number).await?;
    assert_eq!(numbers.len(), 2);
    let template = Template::find_or_fail(template.id).await?;
    let draft = templates::current_draft(&template).await?.unwrap();
    assert_eq!((draft.number, draft.note.as_deref()), (2, Some("shorter")));
    assert_eq!(TemplateVersion::find_or_fail(first.id).await?.subject, first.subject);

    app.post(route!(template_pages::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Spring sale", "kind": "transactional" }))
        .await
        .assert_redirect();
    assert!(
        workspace
            .templates()
            .filter(Template::slug.eq("spring-sale-2"))
            .exists()
            .await?
    );

    Ok(())
}

#[laravel::test]
async fn lint_blocks_approval_until_the_errors_are_fixed(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let (template, broken) = template(
        &workspace,
        TemplateKind::Marketing,
        "<style>p {}</style><p>{{ nickname }}</p>",
    )
    .await?;

    let messages: Vec<(LintLevel, &str)> = broken
        .lint
        .0
        .iter()
        .map(|issue| (issue.level, issue.message.as_str()))
        .collect();
    assert_eq!(
        messages,
        [
            (
                LintLevel::Error,
                "Add a {{ unsubscribe_url }} link so people can leave the list."
            ),
            (
                LintLevel::Warning,
                "No contact has nickname, so {{ nickname }} renders empty."
            ),
            (
                LintLevel::Warning,
                "Some email clients drop <style> blocks; put the styles that matter inline."
            ),
        ]
    );

    app.post(route!(approvals::store, &workspace, &template)?)
        .acting_as(&user)
        .json(json!({ "version_id": broken.id }))
        .await
        .assert_invalid(&["version_id"]);

    let mut template = Template::find_or_fail(template.id).await?;
    let draft = Draft {
        subject: "Hi".into(),
        html: "<p>{{ first_name }}</p><a href=\"{{ unsubscribe_url }}\">Leave</a>".into(),
        text: None,
        note: None,
    };
    let fixed = templates::save(&mut template, draft, VersionSource::Ui, None).await?;
    assert!(!fixed.has_errors());

    app.post(route!(approvals::store, &workspace, &template)?)
        .acting_as(&user)
        .json(json!({ "version_id": fixed.id }))
        .await
        .assert_redirect();
    assert_eq!(
        Template::find_or_fail(template.id).await?.approved_version_id,
        Some(fixed.id)
    );

    Ok(())
}

#[laravel::test]
async fn developers_edit_templates_but_cannot_approve_them(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let (template, version) = template(&workspace, TemplateKind::Transactional, "<p>{{ code }}</p>").await?;
    assert!(version.lint.0.is_empty());

    app.get(route!(template_pages::show, &workspace, &template)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("templates/Show")
        .equals("can_approve", false)
        .equals("preview.subject", "Hi Ana")
        .has_count("versions", 1);
    app.post(route!(approvals::store, &workspace, &template)?)
        .acting_as(&user)
        .json(json!({ "version_id": version.id }))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn the_send_api_renders_the_approved_version_with_its_data(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (user, workspace) = member(Role::Owner).await?;
    verified_domain(&workspace, "acme.io").await?;
    let (_, token) = ApiKey::issue(&workspace, "Test", Scope::Send, &user).await?;
    let (mut template, version) = template(&workspace, TemplateKind::Transactional, "<p>Code {{ code }}</p>").await?;
    let send = json!({ "from": "hi@acme.io", "to": ["ana@example.com"], "template": "welcome", "data": { "first_name": "Ana", "code": "42" } });

    app.post("/v1/send")
        .token(&token)
        .json(send.clone())
        .await
        .assert_status(422)
        .assert_json_path("error.message", "The template welcome has no approved version.");

    templates::approve(&mut template, &version, &user).await?;
    app.post("/v1/send").token(&token).json(send).await.assert_status(202);
    let payload = (*TransientPayload::query().first_or_fail().await?.content).clone();
    assert_eq!(
        (payload.subject.as_str(), payload.html.as_deref()),
        ("Hi Ana", Some("<p>Code 42</p>"))
    );

    app.post("/v1/send")
        .token(&token)
        .json(json!({ "from": "hi@acme.io", "to": ["ana@example.com"], "template": "welcome", "subject": "Hi" }))
        .await
        .assert_status(422);
    app.post("/v1/send")
        .token(&token)
        .json(json!({ "from": "hi@acme.io", "to": ["ana@example.com"], "template": "nope" }))
        .await
        .assert_status(422);

    Ok(())
}

#[laravel::test]
async fn images_on_addresses_email_clients_cannot_reach_are_flagged(_app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let html = r#"<img src="http://cdn.acme.io/a.png"><img alt="x" src='https://localhost:8000/b.png'>
        <img src="https://cdn.acme.io/c.png"><img src="{{ logo }}"><IMG SRC=https://app.test/d.png>
        <img src="http://cdn.acme.io/a.png">"#;
    let (_, version) = template(&workspace, TemplateKind::Transactional, html).await?;

    let messages: Vec<&str> = version.lint.0.iter().map(|issue| issue.message.as_str()).collect();
    assert_eq!(
        messages,
        [
            "Email clients can't load http://cdn.acme.io/a.png; images need a public https address.",
            "Email clients can't load https://localhost:8000/b.png; images need a public https address.",
            "Email clients can't load https://app.test/d.png; images need a public https address.",
        ]
    );

    Ok(())
}

#[laravel::test]
async fn images_upload_once_to_the_public_disk(app: Application) -> laravel::Result<()> {
    let disk = storage::fake("public")?;
    let (user, workspace) = member(Role::Developer).await?;
    let (template, _) = template(&workspace, TemplateKind::Transactional, "<p>Hi</p>").await?;
    let image = Attachment::fake_image("logo.png", 120, 40);

    for _ in 0..2 {
        app.post(route!(template_assets::store, &workspace)?)
            .acting_as(&user)
            .attach("image", image.clone())
            .await
            .assert_redirect();
    }

    let asset = workspace.template_assets().first_or_fail().await?;
    assert_eq!(workspace.template_assets().count().await?, 1);
    assert_eq!(
        (asset.filename.as_str(), asset.content_type.as_str()),
        ("logo.png", "image/png")
    );
    assert!(asset.path.starts_with(&format!("template-assets/{}/", workspace.id)));
    disk.assert_exists(&asset.path).await;

    app.get(route!(template_pages::show, &workspace, &template)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("assets.0.url", asset.url().await?);

    app.delete(route!(template_assets::destroy, &workspace, &asset)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    disk.assert_missing(&asset.path).await;

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_upload_images(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("public")?;
    let (user, workspace) = member(Role::Viewer).await?;

    app.post(route!(template_assets::store, &workspace)?)
        .acting_as(&user)
        .attach("image", Attachment::fake_image("logo.png", 120, 40))
        .await
        .assert_forbidden();

    Ok(())
}
