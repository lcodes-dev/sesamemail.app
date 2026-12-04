//! Sesame as the OAuth authorization server AI apps sign in with before they call `/mcp`.

use std::sync::Arc;

use laravel::cache;
use laravel::db;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::SignedDuration;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use super::decode_base64;
use crate::models::{OauthClient, acceptable_redirect};
use crate::webhooks::PublicOnly;

/// The abilities every AI app gets: everything the template tools do, nothing more.
pub const SCOPE: &str = "templates:read templates:write";

/// Apps change their metadata documents rarely; a day is fresh enough.
const METADATA_FRESH_FOR: SignedDuration = SignedDuration::from_hours(24);

pub fn issuer() -> String {
    laravel::config().app.url.trim_end_matches('/').to_owned()
}

pub fn resource() -> String {
    format!("{}/mcp", issuer())
}

/// The app a sign-in is for. An https client id is the address of a metadata document the app hosts; any other was
/// registered here.
pub async fn client(client_id: &str) -> laravel::Result<Option<OauthClient>> {
    let known = OauthClient::query()
        .filter(OauthClient::client_id.eq(client_id))
        .first()
        .await?;
    if !client_id.starts_with("https://")
        || known
            .as_ref()
            .is_some_and(|client| client.updated_at + METADATA_FRESH_FOR > laravel::now().timestamp())
    {
        return Ok(known);
    }
    let Some(document) = metadata(client_id).await else {
        return Ok(known);
    };
    let name = document.client_name.unwrap_or_else(|| host(client_id));

    match known {
        Some(mut client) => {
            update!(client {
                name: name,
                redirect_uris: db::Json(document.redirect_uris),
            })
            .await?;
            Ok(Some(client))
        }
        None => create!(OauthClient {
            client_id: client_id,
            name: name,
            redirect_uris: db::Json(document.redirect_uris),
        })
        .await
        .map(Some),
    }
}

#[derive(Deserialize)]
struct Metadata {
    client_id: String,
    client_name: Option<String>,
    redirect_uris: Vec<String>,
}

async fn metadata(url: &str) -> Option<Metadata> {
    let response = client::get(url)
        .timeout(5.seconds())
        .configure_transport(|transport| transport.dns_resolver(Arc::new(PublicOnly)))
        .ensure_successful()
        .await
        .inspect_err(|error| tracing::warn!(%error, "couldn't fetch an OAuth client's metadata document"))
        .ok()?;
    let document: Metadata = response.json().ok()?;

    (document.client_id == url
        && !document.redirect_uris.is_empty()
        && document.redirect_uris.iter().all(|uri| acceptable_redirect(uri)))
    .then_some(document)
}

pub fn host(url: &str) -> String {
    client::reqwest::Url::parse(url)
        .ok()
        .and_then(|url| url.host_str().map(str::to_owned))
        .unwrap_or_default()
}

/// What a person allowed, waiting for the app to trade its one-time code for tokens.
#[derive(Serialize, Deserialize)]
pub struct Grant {
    pub user_id: Uuid,
    pub client_id: String,
    pub workspace_id: Uuid,
    pub redirect_uri: String,
    pub code_challenge: String,
}

impl Grant {
    pub async fn code(&self) -> laravel::Result<String> {
        let code = str::random(40);
        cache::put(&key(&code), self, 60.seconds()).await?;

        Ok(code)
    }

    /// The grant a code stands for. A code works once.
    pub async fn redeem(code: &str) -> laravel::Result<Option<Grant>> {
        cache::pull(&key(code)).await
    }

    /// PKCE with S256: only the app that started the sign-in knows the verifier behind the challenge.
    pub fn verifies(&self, verifier: &str) -> bool {
        (43..=128).contains(&verifier.len())
            && decode_base64(&self.code_challenge)
                .is_some_and(|challenge| challenge == Sha256::digest(verifier).as_slice())
    }
}

fn key(code: &str) -> String {
    format!("oauth-code:{}", hex::encode(Sha256::digest(code)))
}
