use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions::invitations;
use crate::http::handlers::settings;
use crate::models::{Membership, Role, TeamPolicy, User, Workspace};

#[laravel::input]
#[validate(authorize(TeamPolicy::manage, route("workspace")))]
pub struct Invite {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
    #[validate(required)]
    role: Role,
}

#[laravel::input]
#[validate(authorize(TeamPolicy::manage, route("workspace")))]
pub struct ChangeRole {
    #[validate(required)]
    role: Role,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<Invite>,
) -> laravel::Result<Redirect> {
    assignable(form.role)?;

    invitations::send(&workspace, &form.email, form.role, &user).await?;
    inertia::flash("toast", format!("Invitation sent to {}.", form.email))?;

    Ok(redirect!(settings::show, &workspace))
}

pub async fn update(
    workspace: Workspace,
    mut membership: Membership,
    Valid(form): Valid<ChangeRole>,
) -> laravel::Result<Redirect> {
    assignable(form.role)?;
    if membership.role == Role::Owner {
        invalid!(role => "The owner's role can't change.");
    }

    update!(membership { role: form.role }).await?;

    Ok(redirect!(settings::show, &workspace))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    membership: Membership,
) -> laravel::Result<Redirect> {
    user.authorize(TeamPolicy::manage, &workspace).await?;
    if membership.role == Role::Owner {
        laravel::abort!(403, "The owner can't be removed.");
    }

    membership.delete().await?;
    inertia::flash("toast", "Removed from the team.")?;

    Ok(redirect!(settings::show, &workspace))
}

/// The owner comes with the workspace, and viewers are support staff looking in.
fn assignable(role: Role) -> laravel::Result<()> {
    if matches!(role, Role::Owner | Role::Viewer) {
        invalid!(role => "Pick admin, developer or campaign manager.");
    }

    Ok(())
}
