use contracts::WorkspaceMode;
use laravel::auth::{Access, policy};
use laravel::model::{Faker, HasMany, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::{Membership, User};

#[model(route_key = "slug")]
pub struct Workspace {
    pub id: Uuid,
    pub slug: String,
    pub name: String,
    pub mode: WorkspaceMode,
    pub sending_status: SendingStatus,
    pub status_note: Option<String>,
    pub home_region: String,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub memberships: HasMany<Membership>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum SendingStatus {
    Sandbox,
    Active,
    Paused,
    Suspended,
}

impl Workspace {
    /// A free slug derived from `name`: lowercase letters, digits and dashes, 3 to 40 characters.
    pub async fn unique_slug(name: &str) -> laravel::Result<String> {
        let mut base: String = str::slug(name).chars().take(33).collect();
        base = base.trim_end_matches('-').to_owned();
        if base.len() < 3 {
            base = "workspace".to_owned();
        }

        let mut slug = base.clone();
        while Workspace::query().filter(Workspace::slug.eq(&slug)).exists().await? {
            slug = format!("{base}-{}", str::random(6).to_lowercase());
        }

        Ok(slug)
    }
}

pub struct WorkspacePolicy;

#[policy]
impl WorkspacePolicy {
    pub async fn view(user: &User, workspace: &Workspace) -> laravel::Result<Access> {
        Ok(match Membership::active(workspace.id, user.id).await? {
            Some(_) => Access::allow(),
            None => Access::deny_as_not_found(),
        })
    }
}

#[factory(Workspace)]
pub struct WorkspaceFactory;

impl WorkspaceFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Workspace> {
        let name = fake.company();
        let slug = format!("{}-{}", str::slug(&name), str::random(6).to_lowercase());

        create!(Workspace {
            slug: slug.chars().take(40).collect::<String>(),
            name: name,
            mode: WorkspaceMode::Byo,
            sending_status: SendingStatus::Active,
            home_region: "eu-west-1",
        })
    }

    pub fn tenant(self) -> Self {
        self.state(|workspace, _| {
            workspace
                .mode(WorkspaceMode::Tenant)
                .sending_status(SendingStatus::Sandbox)
        })
    }
}
