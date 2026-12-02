use laravel::model::{BelongsTo, Faker, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{User, Workspace};

#[model]
pub struct Membership {
    pub id: Uuid,
    pub workspace_id: Uuid,
    pub user_id: Uuid,
    pub role: Role,
    pub status: MembershipStatus,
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
    Viewer,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum MembershipStatus {
    Active,
    Invited,
}

impl Membership {
    /// The user's active membership of the workspace, looked up once per request.
    #[laravel::once]
    pub async fn active(workspace_id: Uuid, user_id: Uuid) -> laravel::Result<Option<Membership>> {
        Membership::first_where(
            Membership::workspace_id.eq(workspace_id)
                & Membership::user_id.eq(user_id)
                & Membership::status.eq(MembershipStatus::Active),
        )
        .await
    }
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
