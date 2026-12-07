use app::actions::audience::{self, Consent, NewMember};
use app::actions::pacer;
use app::http::handlers::campaigns::{self, launches};
use app::http::handlers::dashboard;
use app::http::handlers::templates::{self, approvals};
use app::models::{Campaign, CampaignStatus, ConsentKind, ContactList, Role};
use app::services::aws::FakeAws;
use app::testing::{member, verified_domain};
use laravel::http::client::reqwest::Url;
use laravel::model::create;
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::{Value, json};

const VERIFIER: &str = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
const CHALLENGE: &str = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";
const CALLBACK: &str = "https://claude.ai/api/mcp/auth_callback";

async fn call(app: &Application, token: &str, tool: &str, arguments: Value) -> Value {
    app.post("/mcp")
        .token(token)
        .json(json!({ "jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": { "name": tool, "arguments": arguments } }))
        .header("accept", "application/json, text/event-stream")
        .await
        .assert_ok()
        .json()["result"]["structuredContent"]
        .clone()
}

/// Phase 6's checkpoint: an AI app signs in, writes a template, a person approves it, and a campaign sends it.
#[laravel::test]
async fn an_ai_drafted_template_reaches_inboxes_only_after_a_person_approves_it(
    app: Application,
) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (owner, workspace) = member(Role::Owner).await?;
    verified_domain(&workspace, "acme.io").await?;
    let list = create!(ContactList {
        workspace_id: workspace.id,
        name: "News",
    })
    .await?;
    for email in ["ana@example.com", "bo@example.com"] {
        let member = NewMember {
            email: email.into(),
            name: None,
            attributes: Default::default(),
        };
        audience::subscribe(&list, member, Consent::new(ConsentKind::Api, true)).await?;
    }

    let client_id = app
        .post("/oauth/register")
        .json(json!({ "client_name": "Claude", "redirect_uris": [CALLBACK] }))
        .await
        .assert_status(201)
        .json()["client_id"]
        .as_str()
        .unwrap()
        .to_owned();
    let consent = app
        .post("/oauth/authorize")
        .acting_as(&owner)
        .json(json!({
            "client_id": client_id,
            "redirect_uri": CALLBACK,
            "code_challenge": CHALLENGE,
            "workspace": workspace.slug,
            "allow": true,
        }))
        .await;
    let back = Url::parse(consent.header("location").unwrap()).unwrap();
    let code = back
        .query_pairs()
        .find(|(key, _)| key == "code")
        .unwrap()
        .1
        .into_owned();
    let tokens = app
        .post("/oauth/token")
        .form(vec![
            ("grant_type", "authorization_code"),
            ("client_id", client_id.as_str()),
            ("code", code.as_str()),
            ("redirect_uri", CALLBACK),
            ("code_verifier", VERIFIER),
        ])
        .await
        .assert_ok()
        .json();
    let token = tokens["access_token"].as_str().unwrap();

    let html = "<p>Hello {{ first_name | default(\"there\") }}</p><a href=\"{{ unsubscribe_url }}\">Unsubscribe</a>";
    call(
        &app,
        token,
        "create_template",
        json!({ "name": "Winter news", "kind": "marketing", "subject": "Winter news", "html": html }),
    )
    .await;
    let updated = call(
        &app,
        token,
        "update_template",
        json!({ "template": "winter-news", "subject": "Winter is here", "html": html, "note": "Punchier subject" }),
    )
    .await;
    assert_eq!(updated["version"], 2);

    let template = workspace.templates().first_or_fail().await?;
    assert_eq!(template.approved_version_id, None, "the AI app can't approve");
    app.get(route!(templates::show, &workspace, &template)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("draft.number", 2)
        .equals("draft.source", "mcp")
        .equals("versions.0.token.oauth_client.name", "Claude")
        .equals("ai.connected", "Claude");
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .has_count("ai_drafts", 1)
        .first("ai_drafts", |draft| draft.equals("app", "Claude").etc());

    app.post(route!(approvals::store, &workspace, &template)?)
        .acting_as(&owner)
        .json(json!({ "version_id": template.draft_version_id }))
        .await
        .assert_redirect();
    let template = workspace.templates().first_or_fail().await?;

    app.post(route!(campaigns::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({
            "name": "Winter",
            "list_id": list.id,
            "from_address": "news@acme.io",
            "template_version_id": template.approved_version_id,
        }))
        .await
        .assert_redirect();
    let campaign = workspace.campaigns().first_or_fail().await?;
    app.post(route!(launches::store, &workspace, &campaign)?)
        .acting_as(&owner)
        .await
        .assert_redirect();
    pacer::pace().await?;

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.sent), (CampaignStatus::Completed, 2));
    let sent = app.resolve::<FakeAws>().await.sent();
    assert_eq!(sent.len(), 2);
    assert!(sent.iter().all(|email| email.subject == "Winter is here"));
    assert!(sent[0].html.as_deref().unwrap().contains("Hello there"));

    Ok(())
}
