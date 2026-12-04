use app::http::handlers::ai_connections;
use app::models::{OauthClient, PersonalAccessToken, Role, User, Workspace};
use app::testing::member;
use laravel::http::client::{self, reqwest::Url};
use laravel::testing::prelude::*;
use serde_json::{Value, json};

// The example pair from RFC 7636, appendix B.
const VERIFIER: &str = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
const CHALLENGE: &str = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";
const CALLBACK: &str = "https://claude.ai/api/mcp/auth_callback";

async fn register(app: &Application) -> String {
    app.post("/oauth/register")
        .json(json!({ "client_name": "Claude", "redirect_uris": [CALLBACK] }))
        .await
        .assert_status(201)
        .json()["client_id"]
        .as_str()
        .unwrap()
        .to_owned()
}

/// Allows the app on the consent page and returns the code it gets back.
async fn allow(app: &Application, user: &User, client_id: &str, workspace: &Workspace) -> String {
    let response = app
        .post("/oauth/authorize")
        .acting_as(user)
        .json(json!({
            "client_id": client_id,
            "redirect_uri": CALLBACK,
            "code_challenge": CHALLENGE,
            "state": "xyz",
            "workspace": workspace.slug,
            "allow": true,
        }))
        .await;
    let location = Url::parse(response.header("location").expect("a redirect back to the app")).unwrap();
    assert!(location.as_str().starts_with(CALLBACK));
    let param = |name: &str| {
        location
            .query_pairs()
            .find(|(key, _)| key == name)
            .map(|(_, value)| value.into_owned())
    };
    assert_eq!(param("state").as_deref(), Some("xyz"));

    param("code").expect("a code")
}

async fn token(app: &Application, params: &[(&str, &str)]) -> (StatusCode, Value) {
    let response = app.post("/oauth/token").form(params.to_vec()).await;

    (response.status(), response.json())
}

async fn exchange(app: &Application, client_id: &str, code: &str, verifier: &str) -> (StatusCode, Value) {
    token(
        app,
        &[
            ("grant_type", "authorization_code"),
            ("client_id", client_id),
            ("code", code),
            ("redirect_uri", CALLBACK),
            ("code_verifier", verifier),
        ],
    )
    .await
}

async fn refresh(app: &Application, client_id: &str, refresh_token: &str) -> (StatusCode, Value) {
    token(
        app,
        &[
            ("grant_type", "refresh_token"),
            ("client_id", client_id),
            ("refresh_token", refresh_token),
        ],
    )
    .await
}

async fn mcp(app: &Application, access_token: &Value) -> StatusCode {
    app.post("/mcp")
        .token(access_token.as_str().unwrap())
        .json(json!({ "jsonrpc": "2.0", "id": 1, "method": "tools/list" }))
        .header("accept", "application/json, text/event-stream")
        .await
        .status()
}

#[laravel::test]
async fn apps_discover_how_to_sign_in(app: Application) -> laravel::Result<()> {
    let challenge = app.post("/mcp").json(json!({})).await;
    challenge
        .assert_unauthorized()
        .assert_header_contains("www-authenticate", "/.well-known/oauth-protected-resource/mcp");

    let resource = app
        .get("/.well-known/oauth-protected-resource/mcp")
        .await
        .assert_ok()
        .json();
    assert!(resource["resource"].as_str().unwrap().ends_with("/mcp"));

    let server = app
        .get("/.well-known/oauth-authorization-server")
        .await
        .assert_ok()
        .json();
    assert_eq!(server["issuer"], resource["authorization_servers"][0]);
    assert_eq!(server["code_challenge_methods_supported"], json!(["S256"]));
    assert_eq!(server["client_id_metadata_document_supported"], true);
    assert!(server["token_endpoint"].as_str().unwrap().ends_with("/oauth/token"));
    assert!(
        server["registration_endpoint"]
            .as_str()
            .unwrap()
            .ends_with("/oauth/register")
    );

    Ok(())
}

#[laravel::test]
async fn a_registered_app_signs_in_and_calls_mcp(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let client_id = register(&app).await;

    let query = format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri={CALLBACK}&code_challenge={CHALLENGE}&code_challenge_method=S256&state=xyz"
    );
    app.get(query)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("oauth/Authorize")
        .equals("app", "Claude")
        .equals("app_host", "claude.ai")
        .equals("workspaces.0.slug", &workspace.slug);

    let code = allow(&app, &user, &client_id, &workspace).await;
    let (status, tokens) = exchange(&app, &client_id, &code, VERIFIER).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(tokens["token_type"], "Bearer");
    assert_eq!(tokens["expires_in"], 3600);
    assert_eq!(mcp(&app, &tokens["access_token"]).await, StatusCode::OK);

    let token = user.personal_access_tokens().first_or_fail().await?;
    assert_eq!(token.workspace_id, Some(workspace.id));
    assert!(token.oauth_client_id.is_some() && token.expires_at.is_some());

    Ok(())
}

#[laravel::test]
async fn codes_need_the_verifier_the_redirect_and_work_once(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let client_id = register(&app).await;

    let code = allow(&app, &user, &client_id, &workspace).await;
    let (status, refused) = exchange(&app, &client_id, &code, &VERIFIER.replace('d', "e")).await;
    assert_eq!(
        (status, refused["error"].as_str()),
        (StatusCode::BAD_REQUEST, Some("invalid_grant"))
    );
    let (status, _) = exchange(&app, &client_id, &code, VERIFIER).await;
    assert_eq!(
        status,
        StatusCode::BAD_REQUEST,
        "a code works once, even after a wrong verifier"
    );

    let code = allow(&app, &user, &client_id, &workspace).await;
    let (status, _) = token(
        &app,
        &[
            ("grant_type", "authorization_code"),
            ("client_id", &client_id),
            ("code", &code),
            ("redirect_uri", "https://claude.ai/elsewhere"),
            ("code_verifier", VERIFIER),
        ],
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    app.get(format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri=https://evil.example/cb&code_challenge={CHALLENGE}&code_challenge_method=S256"
    ))
    .acting_as(&user)
    .await
    .assert_inertia()
    .has("error");
    assert_eq!(PersonalAccessToken::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn refresh_tokens_rotate_and_a_reused_one_signs_the_app_out(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let client_id = register(&app).await;
    let code = allow(&app, &user, &client_id, &workspace).await;
    let (_, first) = exchange(&app, &client_id, &code, VERIFIER).await;

    let (status, second) = refresh(&app, &client_id, first["refresh_token"].as_str().unwrap()).await;
    assert_eq!(status, StatusCode::OK);
    assert_ne!(second["refresh_token"], first["refresh_token"]);
    assert_eq!(mcp(&app, &first["access_token"]).await, StatusCode::UNAUTHORIZED);
    assert_eq!(mcp(&app, &second["access_token"]).await, StatusCode::OK);

    let (status, _) = refresh(&app, &client_id, first["refresh_token"].as_str().unwrap()).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(mcp(&app, &second["access_token"]).await, StatusCode::UNAUTHORIZED);

    Ok(())
}

#[laravel::test]
async fn a_disconnected_app_is_signed_out(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let client_id = register(&app).await;
    let code = allow(&app, &user, &client_id, &workspace).await;
    let (_, tokens) = exchange(&app, &client_id, &code, VERIFIER).await;

    app.get(route!(ai_connections::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("ai_connections/Index")
        .has_count("connections", 1)
        .equals("connections.0.name", "Claude");

    let client = OauthClient::query().first_or_fail().await?;
    app.delete(route!(ai_connections::destroy, &workspace, &client)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(mcp(&app, &tokens["access_token"]).await, StatusCode::UNAUTHORIZED);
    let (status, _) = refresh(&app, &client_id, tokens["refresh_token"].as_str().unwrap()).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    Ok(())
}

#[laravel::test]
async fn apps_can_be_known_by_their_metadata_document(app: Application) -> laravel::Result<()> {
    let (user, _) = member(Role::Developer).await?;
    let client_id = "https://app.example/oauth/client.json";
    let http = client::fake().with(
        "app.example/oauth/client.json",
        json!({ "client_id": client_id, "client_name": "Example", "redirect_uris": ["http://localhost/callback"] }),
    );

    app.get(format!(
        "/oauth/authorize?response_type=code&client_id={client_id}&redirect_uri=http://localhost:43123/callback&code_challenge={CHALLENGE}&code_challenge_method=S256"
    ))
    .acting_as(&user)
    .await
    .assert_inertia()
    .equals("app", "Example");
    http.assert_sent_count(1);

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_connect_apps(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;
    let client_id = register(&app).await;

    app.post("/oauth/authorize")
        .acting_as(&user)
        .json(json!({
            "client_id": client_id,
            "redirect_uri": CALLBACK,
            "code_challenge": CHALLENGE,
            "workspace": workspace.slug,
            "allow": true,
        }))
        .await
        .assert_forbidden();

    Ok(())
}
