use laravel::auth::{Access, policy};
use laravel::crypt::Encrypted;
use laravel::db::Builder;
use laravel::model::{BelongsTo, Faker, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::{SignedDuration, Timestamp};
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use crate::config::{Sesame, saas_enabled};
use crate::models::{ConnectionRegion, Identity, Membership, Role, Subject, User, Workspace};
use crate::services::aws::Target;
use crate::services::aws::iam;

#[model]
pub struct AwsConnection {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub credential_mode: CredentialMode,
    pub role_arn: Option<String>,
    #[serde(skip)]
    pub external_id: Option<Encrypted<String>>,
    /// Finds the connection a CloudFormation callback is for, since the external ID itself is encrypted.
    #[serde(skip)]
    pub external_id_digest: Option<String>,
    #[serde(skip)]
    pub stack_id: Option<String>,
    pub template_version: Option<i32>,
    pub access_key_id: Option<String>,
    #[serde(skip)]
    pub secret_access_key: Option<Encrypted<String>>,
    pub credentials_saved_at: Option<Timestamp>,
    pub account_id: Option<String>,
    #[default]
    pub credential_version: i32,
    pub status: ConnectionStatus,
    pub last_error: Option<String>,
    pub last_verified_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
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
            Self::Static => laravel::config().section::<Sesame>().allow_static_keys,
        }
    }
}

const LINK_LIFETIME: SignedDuration = SignedDuration::from_hours(24);

pub fn new_external_id() -> String {
    format!("sesame-{}", str::random(24).to_lowercase())
}

pub fn external_id_digest(external_id: &str) -> String {
    hex::encode(Sha256::digest(external_id.as_bytes()))
}

impl AwsConnection {
    pub async fn of_workspace(workspace: &Workspace) -> laravel::Result<Option<AwsConnection>> {
        AwsConnection::first_where(AwsConnection::workspace_id.eq(workspace.id)).await
    }

    pub async fn by_external_id(external_id: &str) -> laravel::Result<Option<AwsConnection>> {
        AwsConnection::first_where(AwsConnection::external_id_digest.eq(external_id_digest(external_id))).await
    }

    /// Waiting for the customer to create the CloudFormation stack, which reports its role by itself.
    pub fn awaiting_stack(&self) -> bool {
        self.credential_mode == CredentialMode::AssumeRole
            && self.role_arn.is_none()
            && self.status == ConnectionStatus::Pending
    }

    /// A console link isn't kept open forever: after a day the page offers a fresh one.
    pub fn link_expired(&self) -> bool {
        self.awaiting_stack() && laravel::now().timestamp().duration_since(self.updated_at) >= LINK_LIFETIME
    }

    /// The role was made from an older template, so it lacks permissions newer features need.
    pub fn permissions_outdated(&self) -> bool {
        self.stack_id.is_some()
            && self
                .template_version
                .is_some_and(|version| version < iam::TEMPLATE_VERSION)
    }

    /// The regions in use; ones left behind by an account change or a discovery are archived.
    pub fn regions(&self) -> Builder<ConnectionRegion> {
        ConnectionRegion::query()
            .filter(ConnectionRegion::aws_connection_id.eq(self.id) & ConnectionRegion::archived_at.is_null())
    }

    pub async fn region_names(&self) -> laravel::Result<Vec<String>> {
        self.regions()
            .order_by(ConnectionRegion::region.asc())
            .pluck(ConnectionRegion::region)
            .await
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
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner | Role::Admin) => Access::allow(),
            Some(_) => Access::deny("Only workspace owners and admins can change the AWS connection."),
            None => Access::deny_as_not_found(),
        })
    }
}

#[factory(AwsConnection)]
pub struct AwsConnectionFactory;

impl AwsConnectionFactory {
    fn definition(_: &mut Faker) -> impl IntoCreate<AwsConnection> {
        let external_id = new_external_id();

        create!(AwsConnection {
            workspace: Workspace::factory(),
            credential_mode: CredentialMode::AssumeRole,
            role_arn: "arn:aws:iam::123456789012:role/SesameAccess",
            external_id_digest: external_id_digest(&external_id),
            external_id: external_id,
            status: ConnectionStatus::Pending,
        })
    }
}
