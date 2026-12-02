use laravel::cache;
use laravel::db;
use laravel::hash::Password;
use laravel::model::create;
use laravel::prelude::*;

use crate::config::{Sesame, saas_enabled};
use crate::models::{
    ActorType, Audit, Membership, MembershipStatus, PlatformRole, Role, SendingStatus, User, Workspace,
};

pub struct FirstAdmin {
    pub name: String,
    pub email: String,
    pub password: Password,
    pub workspace: Option<String>,
}

/// Creates the platform owner and, without SaaS, their BYO workspace.
///
/// Returns `None` when the install already has users, so a second submission does nothing.
/// Runs setup from `ADMIN_EMAIL` and `ADMIN_PASSWORD` when both are set and the install has no users yet.
pub async fn complete_from_env() -> laravel::Result<Option<User>> {
    let config = laravel::config().section::<Sesame>().clone();
    let (Some(email), Some(password)) = (&config.admin_email, &config.admin_password) else {
        return Ok(None);
    };

    if !db::default_connection()?.schema().has_table("users").await? {
        return Ok(None);
    }

    complete(FirstAdmin {
        name: email.split('@').next().unwrap_or(email).to_owned(),
        email: email.clone(),
        password: Password::from(password.as_str()),
        workspace: config.admin_workspace.clone(),
    })
    .await
}

pub async fn complete(admin: FirstAdmin) -> laravel::Result<Option<User>> {
    cache::lock("setup", 30.seconds())?
        .block(10.seconds())
        .get(async || {
            if User::query().exists().await? {
                return Ok(None);
            }

            db::transaction(async |_| create_admin(&admin).await).await.map(Some)
        })
        .await
}

async fn create_admin(admin: &FirstAdmin) -> laravel::Result<User> {
    let user = create!(User {
        name: admin.name.as_str(),
        email: admin.email.to_lowercase(),
        password: &admin.password,
        platform_role: PlatformRole::Owner,
        email_verified_at: laravel::now(),
    })
    .await?;

    let mut audit = Audit::new((ActorType::User, Some(user.id)), "setup.completed");

    if !saas_enabled() {
        let name = admin.workspace.as_deref().unwrap_or(&admin.name);
        let workspace = create!(Workspace {
            slug: Workspace::unique_slug(name).await?,
            name: name,
            mode: contracts::WorkspaceMode::Byo,
            sending_status: SendingStatus::Active,
            home_region: laravel::config().section::<Sesame>().aws_region.as_str(),
        })
        .await?;

        create!(Membership {
            workspace_id: workspace.id,
            user_id: user.id,
            role: Role::Owner,
            status: MembershipStatus::Active,
        })
        .await?;

        audit.workspace_id = Some(workspace.id);
        audit.target = Some(("workspace", workspace.id.to_string()));
    }

    audit.record().await?;

    Ok(user)
}
