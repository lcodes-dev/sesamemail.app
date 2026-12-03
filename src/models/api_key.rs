use laravel::auth::{Access, Authenticatable, policy};
use laravel::hash::PasswordHash;
use laravel::model::{BelongsTo, create, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Membership, Role, User, Workspace, hash_token};

const PREFIX: &str = "ssm_live_";

#[model]
pub struct ApiKey {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub name: String,
    pub public_id: String,
    #[serde(skip)]
    pub key_hash: String,
    pub hint: String,
    pub scope: Scope,
    pub last_used_at: Option<Timestamp>,
    pub revoked_at: Option<Timestamp>,
    pub created_by: Option<Uuid>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Scope {
    Full,
    Send,
    Read,
}

impl ApiKey {
    /// Creates a key and returns its plaintext with it. Only the hash is stored, so the plaintext is shown once.
    pub async fn issue(
        workspace: &Workspace,
        name: &str,
        scope: Scope,
        user: &User,
    ) -> laravel::Result<(Self, String)> {
        let public_id = str::random(12).to_lowercase();
        let secret = str::random(32);
        let plaintext = format!("{PREFIX}{public_id}_{secret}");

        let key = create!(ApiKey {
            workspace_id: workspace.id,
            name: name,
            public_id: public_id,
            key_hash: hash_token(&plaintext),
            hint: &secret[secret.len() - 4..],
            scope: scope,
            created_by: Some(user.id),
        })
        .await?;

        Ok((key, plaintext))
    }

    pub async fn active(plaintext: &str) -> laravel::Result<Option<Self>> {
        if !plaintext.starts_with(PREFIX) {
            return Ok(None);
        }

        ApiKey::query()
            .filter(ApiKey::key_hash.eq(hash_token(plaintext)) & ApiKey::revoked_at.is_null())
            .first()
            .await
    }

    pub fn can(&self, scope: Scope) -> bool {
        self.scope == Scope::Full || self.scope == scope
    }
}

impl Authenticatable for ApiKey {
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

pub struct ApiKeyPolicy;

#[policy]
impl ApiKeyPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::active(workspace.id, user.id).await? {
            Some(membership) if matches!(membership.role, Role::Owner | Role::Admin | Role::Developer) => {
                Access::allow()
            }
            Some(_) => Access::deny("Only owners, admins and developers can manage API keys."),
            None => Access::deny_as_not_found(),
        })
    }
}
