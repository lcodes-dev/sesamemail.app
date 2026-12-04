use laravel::auth::Authenticatable;
use laravel::db;
use laravel::hash::PasswordHash;
use laravel::model::{BelongsTo, create, model};
use laravel::str::{self, Uuid};
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};

use crate::models::{User, Workspace, hash_token};

const PREFIX: &str = "ssm_pat_";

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
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub user: BelongsTo<User>,
    #[belongs_to]
    pub workspace: BelongsTo<Option<Workspace>>,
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
        let public_id = str::random(12).to_lowercase();
        let secret = str::random(32);
        let plaintext = format!("{PREFIX}{public_id}_{secret}");

        let token = create!(PersonalAccessToken {
            user_id: user.id,
            workspace_id: workspace.map(|workspace| workspace.id),
            name: name,
            public_id: public_id,
            token_hash: hash_token(&plaintext),
            hint: &secret[secret.len() - 4..],
            abilities: db::Json(abilities),
        })
        .await?;

        Ok((token, plaintext))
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
