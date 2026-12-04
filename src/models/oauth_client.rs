use laravel::db;
use laravel::http::client::reqwest::Url;
use laravel::model::{HasMany, model};
use laravel::str::Uuid;
use laravel::time::Timestamp;

use crate::models::PersonalAccessToken;

/// An AI app that signs people in to Sesame: registered by itself, or known by its client metadata document's URL.
#[model]
pub struct OauthClient {
    pub id: Uuid,
    pub client_id: String,
    pub name: String,
    pub redirect_uris: db::Json<Vec<String>>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub personal_access_tokens: HasMany<PersonalAccessToken>,
}

impl OauthClient {
    /// Where the app lives: its metadata document's host, or else where it sends people back to.
    pub fn host(&self) -> String {
        std::iter::once(&self.client_id)
            .chain(&self.redirect_uris.0)
            .find_map(|url| Url::parse(url).ok()?.host_str().map(str::to_owned))
            .unwrap_or_default()
    }

    /// Desktop apps listen on a loopback port they pick per sign-in, so loopback addresses match on any port.
    pub fn allows_redirect(&self, uri: &str) -> bool {
        let Ok(wanted) = Url::parse(uri) else {
            return false;
        };
        self.redirect_uris
            .0
            .iter()
            .filter_map(|known| Url::parse(known).ok())
            .any(|mut known| {
                if is_loopback(&known) && is_loopback(&wanted) {
                    let _ = known.set_port(wanted.port());
                }
                known == wanted
            })
    }
}

/// Https anywhere, plain http only back to the user's own machine, or an app's own scheme.
pub fn acceptable_redirect(uri: &str) -> bool {
    Url::parse(uri).is_ok_and(|url| match url.scheme() {
        "https" => true,
        "http" => is_loopback(&url),
        "javascript" | "data" | "file" | "vbscript" | "about" | "blob" => false,
        _ => true,
    })
}

fn is_loopback(url: &Url) -> bool {
    url.scheme() == "http" && matches!(url.host_str(), Some("localhost" | "127.0.0.1" | "[::1]"))
}
