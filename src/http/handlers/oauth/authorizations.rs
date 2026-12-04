use laravel::http::client::reqwest::Url;
use laravel::inertia::{self, props};
use laravel::prelude::*;
use serde_json::json;

use crate::mcp::oauth::{self, Grant};
use crate::models::{MarketingPolicy, OauthClient, User, Workspace};

#[laravel::query]
pub struct AuthorizationRequest {
    response_type: Option<String>,
    client_id: Option<String>,
    redirect_uri: Option<String>,
    code_challenge: Option<String>,
    code_challenge_method: Option<String>,
    state: Option<String>,
}

#[laravel::input]
#[validate(anyone)]
pub struct Decision {
    #[validate(required)]
    client_id: String,
    #[validate(required)]
    redirect_uri: String,
    #[validate(required)]
    code_challenge: String,
    state: Option<String>,
    workspace: Option<String>,
    allow: bool,
}

/// The consent page an AI app sends a person to when it signs in.
pub async fn create(
    Authenticated(user): Authenticated<User>,
    Query(request): Query<AuthorizationRequest>,
) -> laravel::Result<Response> {
    let redirect_uri = request.redirect_uri.unwrap_or_default();
    let Some(client) = trusted(request.client_id.as_deref().unwrap_or_default(), &redirect_uri).await? else {
        return Ok(inertia::render(
            "oauth/Authorize",
            props! { error => "This app's sign-in link is broken: Sesame doesn't know it or where it wants to go back to." },
        )
        .into_response());
    };
    let Some(code_challenge) = request
        .code_challenge
        .filter(|_| request.response_type.as_deref() == Some("code"))
        .filter(|_| request.code_challenge_method.as_deref() == Some("S256"))
    else {
        return back_to_app(&redirect_uri, &[("error", "invalid_request")], request.state.as_deref());
    };

    let mut workspaces = Vec::new();
    for workspace in Workspace::of_member(&user).get().await? {
        if user.can(MarketingPolicy::edit, &workspace).await? {
            workspaces.push(json!({ "slug": workspace.slug, "name": workspace.name }));
        }
    }

    Ok(inertia::render(
        "oauth/Authorize",
        props! {
            app => client.name,
            app_host => oauth::host(&redirect_uri),
            workspaces,
            request => json!({
                "client_id": client.client_id,
                "redirect_uri": redirect_uri,
                "code_challenge": code_challenge,
                "state": request.state,
            }),
        },
    )
    .into_response())
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    Valid(decision): Valid<Decision>,
) -> laravel::Result<Response> {
    if trusted(&decision.client_id, &decision.redirect_uri).await?.is_none() {
        return Err(laravel::abort(400));
    }
    let state = decision.state.as_deref();
    if !decision.allow {
        return back_to_app(&decision.redirect_uri, &[("error", "access_denied")], state);
    }
    let workspace = Workspace::of_member(&user)
        .filter(Workspace::slug.eq(decision.workspace.unwrap_or_default()))
        .first()
        .await?
        .or_abort(404)?;
    user.authorize(MarketingPolicy::edit, &workspace).await?;

    let code = Grant {
        user_id: user.id,
        client_id: decision.client_id,
        workspace_id: workspace.id,
        redirect_uri: decision.redirect_uri.clone(),
        code_challenge: decision.code_challenge,
    }
    .code()
    .await?;

    back_to_app(&decision.redirect_uri, &[("code", &code)], state)
}

/// The app, when the redirect address is one it registered: only then can the code safely go there.
async fn trusted(client_id: &str, redirect_uri: &str) -> laravel::Result<Option<OauthClient>> {
    Ok(oauth::client(client_id)
        .await?
        .filter(|client| client.allows_redirect(redirect_uri)))
}

fn back_to_app(redirect_uri: &str, params: &[(&str, &str)], state: Option<&str>) -> laravel::Result<Response> {
    let mut url = Url::parse(redirect_uri).map_err(|_| laravel::abort(400))?;
    url.query_pairs_mut()
        .extend_pairs(params)
        .extend_pairs(state.map(|state| ("state", state)))
        .append_pair("iss", &oauth::issuer());

    Ok(inertia::location(url.as_str())?.into_response())
}
