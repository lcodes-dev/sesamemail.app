use laravel::auth::Authenticatable;
use laravel::db;
use laravel::hash::PasswordHash;
use laravel::model::{BelongsTo, create, model, update};
use laravel::str::{self, Uuid};
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{OauthClient, User, Workspace, hash_token};

const PREFIX: &str = "ssm_pat_";
const REFRESH_PREFIX: &str = "ssm_rt_";

/// An AI app's access token is short-lived; its refresh token keeps it signed in.
pub const ACCESS_LIFETIME: SignedDuration = SignedDuration::from_hours(1);
/// An AI app that goes unused this long has to sign in again.
const REFRESH_LIFETIME: SignedDuration = SignedDuration::from_hours(30 * 24);

/// Lets an AI harness act for a user over MCP, optionally in one workspace only.
#[model]
pub struct PersonalAccessToken {
    pub id: Uuid,
    pub user_id: Uuid,
    pub workspace_id: Option<Uuid>,
    pub name: String,
    pub public_id: String,
    #[serde(skip)]
    pub token_hash: String,
    pub hint: String,
    pub abilities: db::Json<Vec<Ability>>,
    pub last_used_at: Option<Timestamp>,
    pub expires_at: Option<Timestamp>,
    pub revoked_at: Option<Timestamp>,
    pub oauth_client_id: Option<Uuid>,
    #[serde(skip)]
    pub refresh_token_hash: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
    #[belongs_to]
    pub workspace: BelongsTo<Option<Workspace>>,
    #[belongs_to]
    pub oauth_client: BelongsTo<Option<OauthClient>>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub enum Ability {
    #[serde(rename = "templates:read")]
    TemplatesRead,
    #[serde(rename = "templates:write")]
    TemplatesWrite,
}

impl PersonalAccessToken {
    /// Creates a token and returns its plaintext with it. Only the hash is stored, so the plaintext is shown once.
    pub async fn issue(
        user: &User,
        name: &str,
        workspace: Option<&Workspace>,
        abilities: Vec<Ability>,
    ) -> laravel::Result<(Self, String)> {
        let (plaintext, public_id, hint) = new_plaintext();
        let token = create!(PersonalAccessToken {
            user_id: user.id,
            workspace_id: workspace.map(|workspace| workspace.id),
            name: name,
            public_id: public_id,
            token_hash: hash_token(&plaintext),
            hint: hint,
            abilities: db::Json(abilities),
        })
        .await?;

        Ok((token, plaintext))
    }

    /// Signs an AI app in to one workspace, returning its access and refresh tokens.
    pub async fn connect(user_id: Uuid, client: &OauthClient, workspace_id: Uuid) -> laravel::Result<(String, String)> {
        let (plaintext, public_id, hint) = new_plaintext();
        let refresh = format!("{REFRESH_PREFIX}{}", str::random(40));
        create!(PersonalAccessToken {
            user_id: user_id,
            workspace_id: Some(workspace_id),
            name: &client.name,
            public_id: public_id,
            token_hash: hash_token(&plaintext),
            hint: hint,
            abilities: db::Json(vec![Ability::TemplatesRead, Ability::TemplatesWrite]),
            expires_at: Some(laravel::now().timestamp() + ACCESS_LIFETIME),
            oauth_client_id: Some(client.id),
            refresh_token_hash: Some(hash_token(&refresh)),
        })
        .await?;

        Ok((plaintext, refresh))
    }

    /// Trades a refresh token for new tokens, once. A refresh token used twice has leaked, so that signs the app out.
    pub async fn rotate(client: &OauthClient, plaintext: &str) -> laravel::Result<Option<(String, String)>> {
        let Some(mut token) = PersonalAccessToken::query()
            .filter(
                PersonalAccessToken::refresh_token_hash.eq(hash_token(plaintext))
                    & PersonalAccessToken::oauth_client_id.eq(client.id),
            )
            .first()
            .await?
        else {
            return Ok(None);
        };
        if token.revoked_at.is_some() {
            Self::disconnect(token.user_id, client).await?;
            return Ok(None);
        }
        let Some(workspace_id) = token
            .workspace_id
            .filter(|_| token.created_at + REFRESH_LIFETIME > laravel::now().timestamp())
        else {
            return Ok(None);
        };
        update!(token {
            revoked_at: Some(laravel::now())
        })
        .await?;

        Self::connect(token.user_id, client, workspace_id).await.map(Some)
    }

    /// Signs the app out of every workspace the user connected it to.
    pub async fn disconnect(user_id: Uuid, client: &OauthClient) -> laravel::Result<u64> {
        update!(PersonalAccessToken::query().filter(
            PersonalAccessToken::user_id.eq(user_id)
                & PersonalAccessToken::oauth_client_id.eq(client.id)
                & PersonalAccessToken::revoked_at.is_null()
        ) {
            revoked_at: Some(laravel::now())
        })
        .await
    }

    pub async fn active(plaintext: &str) -> laravel::Result<Option<Self>> {
        if !plaintext.starts_with(PREFIX) {
            return Ok(None);
        }

        PersonalAccessToken::query()
            .filter(
                PersonalAccessToken::token_hash.eq(hash_token(plaintext))
                    & PersonalAccessToken::revoked_at.is_null()
                    & (PersonalAccessToken::expires_at.is_null()
                        | PersonalAccessToken::expires_at.gt(laravel::now().timestamp())),
            )
            .first()
            .await
    }

    pub fn can(&self, ability: Ability) -> bool {
        self.abilities.0.contains(&ability)
    }
}

/// The plaintext token, its public id and the hint shown for it.
fn new_plaintext() -> (String, String, String) {
    let public_id = str::random(12).to_lowercase();
    let secret = str::random(32);
    let hint = secret[secret.len() - 4..].to_owned();

    (format!("{PREFIX}{public_id}_{secret}"), public_id, hint)
}

impl Authenticatable for PersonalAccessToken {
    type Id = Uuid;

    fn auth_id(&self) -> Uuid {
        self.id
    }

    fn auth_password(&self) -> Option<&PasswordHash> {
        None
    }

    fn remember_token(&self) -> Option<&str> {
        None
    }
}

/// One tool call an AI harness made, for the activity feed next to the template.
#[model]
pub struct McpCall {
    pub id: Uuid,
    pub workspace_id: Option<Uuid>,
    pub personal_access_token_id: Uuid,
    pub tool: String,
    pub summary: String,
    pub created_at: Timestamp,
}

impl McpCall {
    pub async fn record(
        token: &PersonalAccessToken,
        workspace: Option<&Workspace>,
        tool: &str,
        summary: impl Into<String>,
    ) -> laravel::Result<()> {
        create!(McpCall {
            workspace_id: workspace.map(|workspace| workspace.id),
            personal_access_token_id: token.id,
            tool: tool,
            summary: summary.into(),
        })
        .await
        .map(drop)
    }

    pub async fn prune() -> laravel::Result<()> {
        McpCall::query()
            .filter(McpCall::created_at.lt(laravel::now().timestamp() - SignedDuration::from_hours(30 * 24)))
            .delete()
            .await
            .map(drop)
    }
}
