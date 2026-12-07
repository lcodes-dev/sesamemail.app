use app::actions::audience::{self, Consent, NewMember};
use app::actions::templates::{self, Draft};
use app::http::handlers::templates::{self as template_pages, preview_shares, test_sends};
use app::models::{ConsentKind, ContactList, Role, Source, Template, TemplateKind, Workspace};
use app::testing::{member, verified_domain};
use laravel::model::create;
use laravel::testing::prelude::*;
use laravel::time::SignedDuration;
use laravel::{queue, url};
use serde_json::json;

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
        html: "<p>{{ city }}</p><a href=\"{{ unsubscribe_url }}\">Leave</a>".into(),
        text: None,
        note: None,
    };
    templates::save(&mut template, draft, None).await?;

    Ok(template)
}

async fn subscribe(list: &ContactList, email: &str, name: Option<&str>, city: Option<&str>) -> laravel::Result<()> {
    let mut attributes = serde_json::Map::new();
    if let Some(city) = city {
        attributes.insert("city".into(), json!(city));
    }
    let member = NewMember {
        email: email.into(),
        name: name.map(Into::into),
        attributes,
    };
    audience::subscribe(list, member, Consent::new(ConsentKind::Api, true)).await?;

    Ok(())
}

#[laravel::test]
async fn missing_fields_render_empty_and_count_the_contacts_lacking_them(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let template = welcome(&workspace).await?;
    let list = create!(ContactList {
        workspace_id: workspace.id,
        name: "News",
    })
    .await?;
    subscribe(&list, "bo@example.com", None, Some("Porto")).await?;
    subscribe(&list, "cy@example.com", None, None).await?;
    app.travel(SignedDuration::from_mins(1));
    subscribe(&list, "ana@example.com", Some("Ana Lima"), Some("Lisbon")).await?;

    app.get(route!(template_pages::show, &workspace, &template)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("sample", "typical")
        .equals("preview.subject", "Hi Ana")
        .has_count("missing", 0);

    app.get(format!(
        "{}?sample=missing",
        route!(template_pages::show, &workspace, &template)?
    ))
    .acting_as(&user)
    .await
    .assert_inertia()
    .equals("sample", "missing")
    .equals("preview.subject", "Hi")
    .equals(
        "missing",
        json!([{ "variable": "first_name", "contacts": 2 }, { "variable": "city", "contacts": 1 }]),
    );

    Ok(())
}

#[laravel::test]
async fn members_send_the_draft_to_themselves(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (user, workspace) = member(Role::CampaignManager).await?;
    let template = welcome(&workspace).await?;

    app.post(route!(test_sends::store, &workspace, &template)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(workspace.messages().count().await?, 0, "no sender is verified yet");

    verified_domain(&workspace, "acme.io").await?;
    app.post(route!(test_sends::store, &workspace, &template)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    let message = workspace.messages().first_or_fail().await?;
    assert_eq!(message.source, Source::Test);
    assert_eq!(message.recipients_preview, user.email);

    Ok(())
}

#[laravel::test]
async fn share_links_show_sample_data_for_a_week(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let template = welcome(&workspace).await?;

    app.post(route!(preview_shares::store, &workspace, &template)?)
        .acting_as(&user)
        .follow_redirects()
        .await
        .assert_inertia()
        .has_flash("share_url");

    let draft = templates::current_draft(&template).await?.unwrap();
    let url = url::temporary_signed_route(preview_shares::show, 7.days(), &draft)?;

    app.get(&url)
        .await
        .assert_ok()
        .assert_see("Hi Ana")
        .assert_header_contains("content-security-policy", "default-src 'none'");
    app.get(url.replace("signature=", "signature=0"))
        .await
        .assert_forbidden();

    app.travel(SignedDuration::from_hours(8 * 24));
    app.get(&url).await.assert_forbidden();

    Ok(())
}
