use laravel::auth::{Access, Authenticatable, RememberToken, policy};
use laravel::hash::PasswordHash;
use laravel::mail::Address;
use laravel::model::{Faker, HasMany, IntoCreate, create, factory, model};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::models::PersonalAccessToken;

#[model]
#[derive(Authenticatable)]
pub struct User {
    pub id: Uuid,
    pub name: String,
    pub email: String,
    pub email_verified_at: Option<Timestamp>,
    #[serde(skip)]
    pub password: PasswordHash,
    #[serde(skip)]
    pub remember_token: Option<RememberToken>,
    pub platform_role: Option<PlatformRole>,
    pub last_seen_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub personal_access_tokens: HasMany<PersonalAccessToken>,
}

impl From<&User> for Address {
    fn from(user: &User) -> Self {
        Address::new(&user.email).with_name(&user.name)
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum PlatformRole {
    Owner,
    Support,
}

/// Support staff can look and handle tenants day to day; only owners change how the platform itself runs.
pub struct PlatformPolicy;

#[policy]
impl PlatformPolicy {
    pub fn handle_tenants(user: &User) -> Access {
        match user.platform_role {
            Some(_) => Access::allow(),
            None => Access::deny_as_not_found(),
        }
    }

    pub fn operate(user: &User) -> Access {
        match user.platform_role {
            Some(PlatformRole::Owner) => Access::allow(),
            Some(PlatformRole::Support) => Access::deny("Only platform owners can do that."),
            None => Access::deny_as_not_found(),
        }
    }
}

#[factory(User)]
pub struct UserFactory;

impl UserFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<User> {
        create!(User {
            name: fake.name(),
            email: fake.unique().email().to_lowercase(),
            email_verified_at: laravel::now(),
            password: "password",
        })
    }

    pub fn platform(self, role: PlatformRole) -> Self {
        self.state(move |user, _| user.platform_role(role))
    }

    pub fn unverified(self) -> Self {
        self.state(|user, _| user.email_verified_at(None::<Timestamp>))
    }
}
