use laravel::auth::{Access, policy};
use laravel::db::Condition;
use laravel::model::{BelongsTo, Faker, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::SignedDuration;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use crate::models::{PlatformRole, User, Workspace};

#[model]
pub struct Membership {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub user_id: Uuid,
    pub role: Role,
    pub status: MembershipStatus,
    #[serde(skip)]
    pub invite_token_hash: Option<String>,
    pub invited_by: Option<Uuid>,
    pub invited_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub workspace: BelongsTo<Workspace>,
    #[belongs_to]
    pub user: BelongsTo<User>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Role {
    Owner,
    Admin,
    Developer,
    CampaignManager,
    /// Never assigned: support staff look around a tenant's workspace with it.
    Viewer,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MembershipStatus {
    Active,
    Invited,
}

impl Membership {
    pub fn is_active_for(user: &User) -> Condition {
        Membership::user_id.eq(user.id) & Membership::status.eq(MembershipStatus::Active)
    }

    /// The user's role in the workspace: their own active membership, or the one a platform admin acts with
    /// while opened as the tenant.
    #[laravel::once]
    pub async fn role_of(workspace_id: Uuid, user_id: Uuid) -> laravel::Result<Option<Role>> {
        if let Some(impersonation) = Impersonation::current()
            && impersonation.workspace_id == workspace_id
            && impersonation.admin_id == user_id
        {
            return Ok(Some(impersonation.role));
        }

        let membership = Membership::first_where(
            Membership::workspace_id.eq(workspace_id)
                & Membership::user_id.eq(user_id)
                & Membership::status.eq(MembershipStatus::Active),
        )
        .await?;

        Ok(membership.map(|membership| membership.role))
    }

    pub async fn invited_by_token(token: &str) -> laravel::Result<Option<Membership>> {
        let membership = Membership::query()
            .filter(
                Membership::invite_token_hash.eq(hash_token(token)) & Membership::status.eq(MembershipStatus::Invited),
            )
            .with(Membership::workspace)
            .with(Membership::user)
            .first()
            .await?;

        Ok(membership.filter(|membership| {
            membership
                .invited_at
                .is_some_and(|invited_at| invited_at + INVITATION_LIFETIME > laravel::now().into())
        }))
    }
}

pub const INVITATION_LIFETIME: SignedDuration = SignedDuration::from_hours(7 * 24);

pub fn hash_token(token: &str) -> String {
    hex::encode(Sha256::digest(token.as_bytes()))
}

#[factory(Membership)]
pub struct MembershipFactory;

impl MembershipFactory {
    fn definition(_: &mut Faker) -> impl IntoCreate<Membership> {
        create!(Membership {
            workspace: Workspace::factory(),
            user: User::factory(),
            role: Role::Owner,
            status: MembershipStatus::Active,
        })
    }

    pub fn role(self, role: Role) -> Self {
        self.state(move |membership, _| membership.role(role))
    }

    pub fn invited(self) -> Self {
        self.state(|membership, _| membership.status(MembershipStatus::Invited))
    }
}

/// Senders, API keys and webhooks: the day-to-day sending setup.
pub struct SendingPolicy;

#[policy]
impl SendingPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner | Role::Admin | Role::Developer) => Access::allow(),
            Some(_) => Access::deny("Only owners, admins and developers can change the sending setup."),
            None => Access::deny_as_not_found(),
        })
    }
}

/// Editing and approving templates, and connecting AI apps that edit them.
pub struct TemplatePolicy;

#[policy]
impl TemplatePolicy {
    pub async fn edit(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Viewer) => Access::deny("Support can only look."),
            Some(_) => Access::allow(),
            None => Access::deny_as_not_found(),
        })
    }
}

/// Campaigns and the audience they go to: lists, contacts, imports and suppressions.
pub struct MarketingPolicy;

#[policy]
impl MarketingPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner | Role::Admin | Role::CampaignManager) => Access::allow(),
            Some(_) => Access::deny("Only owners, admins and campaign managers can change campaigns and the audience."),
            None => Access::deny_as_not_found(),
        })
    }
}

/// Inviting teammates, changing their roles and removing them.
pub struct TeamPolicy;

#[policy]
impl TeamPolicy {
    pub async fn manage(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::role_of(workspace.id, user.id).await? {
            Some(Role::Owner | Role::Admin) => Access::allow(),
            Some(_) => Access::deny("Only owners and admins can manage the team."),
            None => Access::deny_as_not_found(),
        })
    }
}

/// A platform admin who opened a tenant workspace from the admin area, acting in it with a role of their own.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Impersonation {
    pub workspace_id: Uuid,
    pub admin_id: Uuid,
    pub role: Role,
}

impl Impersonation {
    pub const SESSION_KEY: &str = "impersonating";

    /// Owners can fix things for a tenant, support staff can only look.
    pub fn new(workspace_id: Uuid, admin: &User) -> Option<Self> {
        let role = match admin.platform_role? {
            PlatformRole::Owner => Role::Admin,
            PlatformRole::Support => Role::Viewer,
        };

        Some(Self {
            workspace_id,
            admin_id: admin.id,
            role,
        })
    }

    pub fn current() -> Option<Self> {
        laravel::context::get_hidden("impersonation")
    }

    pub fn begin(self) {
        laravel::context::add_hidden("impersonation", self);
    }
}
