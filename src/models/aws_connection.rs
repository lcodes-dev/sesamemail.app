use laravel::auth::{Access, policy};
use laravel::crypt::Encrypted;
use laravel::model::{BelongsTo, Faker, HasMany, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::config::{Sesame, saas_enabled};
use crate::models::{ConnectionRegion, Identity, Membership, Role, Subject, User, Workspace, WorkspaceMode};
use crate::services::aws::Target;

#[model]
pub struct AwsConnection {
    pub id: Uuid,
    pub workspace_id: Option<Uuid>,
    #[default]
    pub serves_tenants: bool,
    pub credential_mode: CredentialMode,
    pub role_arn: Option<String>,
    #[serde(skip)]
    pub external_id: Option<Encrypted<String>>,
    pub access_key_id: Option<String>,
    #[serde(skip)]
    pub secret_access_key: Option<Encrypted<String>>,
    pub account_id: Option<String>,
    #[default]
    pub credential_version: i32,
    pub status: ConnectionStatus,
    pub last_error: Option<String>,
    pub last_verified_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Option<Workspace>>,
    #[has_many]
    pub regions: HasMany<ConnectionRegion>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum CredentialMode {
    Workload,
    Static,
    AssumeRole,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum ConnectionStatus {
    Pending,
    Ready,
    Degraded,
    Failed,
}

impl CredentialMode {
    pub fn allowed(self, workload_available: bool) -> bool {
        match self {
            Self::AssumeRole => workload_available,
            Self::Workload => workload_available && !saas_enabled(),
            Self::Static => static_keys_allowed(),
        }
    }
}

fn static_keys_allowed() -> bool {
    laravel::config().section::<Sesame>().allow_static_keys && !saas_enabled()
}

pub fn new_external_id() -> String {
    format!("sesame-{}", str::random(24).to_lowercase())
}

impl AwsConnection {
    pub async fn of_workspace(workspace: &Workspace) -> laravel::Result<Option<AwsConnection>> {
        AwsConnection::first_where(AwsConnection::workspace_id.eq(workspace.id)).await
    }

    /// The one connection tenant workspaces send through, once an admin has turned it on.
    pub async fn serving() -> laravel::Result<Option<AwsConnection>> {
        AwsConnection::first_where(AwsConnection::serves_tenants.eq(true)).await
    }

    pub async fn sorted_regions(&self) -> laravel::Result<Vec<ConnectionRegion>> {
        self.regions().order_by(ConnectionRegion::region.asc()).get().await
    }

    pub fn target(&self, region: &str) -> Target {
        Target {
            connection: self.id,
            region: region.to_owned(),
        }
    }

    pub fn subject(&self) -> Subject {
        Subject {
            kind: "aws_connection",
            id: self.id,
        }
    }

    /// A newer save replaced the credentials a workflow was started with, so that workflow must stop.
    pub async fn current(id: Uuid, credential_version: i32) -> laravel::Result<AwsConnection> {
        let connection = AwsConnection::find_or_fail(id).await?;

        if connection.credential_version != credential_version {
            return Err(laravel::workflow::fatal(Superseded));
        }
        Ok(connection)
    }

    pub async fn account_taken(&self, account_id: &str) -> laravel::Result<bool> {
        AwsConnection::query()
            .filter(AwsConnection::account_id.eq(account_id) & AwsConnection::id.ne(self.id))
            .exists()
            .await
    }

    pub async fn has_identities_outside(&self, account_id: &str) -> laravel::Result<bool> {
        Identity::query()
            .filter(Identity::aws_connection_id.eq(self.id) & Identity::account_id.ne(account_id))
            .exists()
            .await
    }
}

#[derive(Debug, thiserror::Error)]
#[error("superseded by newer credentials")]
pub struct Superseded;

pub struct AwsConnectionPolicy;

#[policy]
impl AwsConnectionPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        if workspace.mode != WorkspaceMode::Byo {
            return Ok(Access::deny_as_not_found());
        }

        Ok(match Membership::active(workspace.id, user.id).await? {
            Some(membership) if matches!(membership.role, Role::Owner | Role::Admin) => Access::allow(),
            Some(_) => Access::deny("Only workspace owners and admins can change the AWS connection."),
            None => Access::deny_as_not_found(),
        })
    }
}

#[factory(AwsConnection)]
pub struct AwsConnectionFactory;

impl AwsConnectionFactory {
    fn definition(_: &mut Faker) -> impl IntoCreate<AwsConnection> {
        create!(AwsConnection {
            workspace: Workspace::factory(),
            credential_mode: CredentialMode::AssumeRole,
            role_arn: "arn:aws:iam::123456789012:role/SesameAccess",
            external_id: new_external_id(),
            status: ConnectionStatus::Pending,
        })
    }
}
