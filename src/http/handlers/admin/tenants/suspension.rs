use laravel::inertia;
use laravel::prelude::*;

use crate::actions::tenants;
use crate::http::handlers::admin::tenants as tenant_pages;
use crate::models::{ActorType, PlatformPolicy, SendingStatus, User, Workspace};

#[laravel::input]
#[validate(authorize(PlatformPolicy::operate))]
pub struct Suspension {
    #[validate(required, max_length(500))]
    note: String,
}

/// The API refuses its sends and its pages turn read-only.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut workspace: Workspace,
    Valid(form): Valid<Suspension>,
) -> laravel::Result<Redirect> {
    tenants::change_status(
        &mut workspace,
        SendingStatus::Suspended,
        Some(form.note),
        (ActorType::PlatformAdmin, Some(user.id)),
    )
    .await?;
    inertia::flash("toast", format!("{} is suspended.", workspace.name))?;

    Ok(redirect!(tenant_pages::show, &workspace))
}

pub async fn destroy(Authenticated(user): Authenticated<User>, mut workspace: Workspace) -> laravel::Result<Redirect> {
    user.authorize(PlatformPolicy::operate, ()).await?;

    tenants::change_status(
        &mut workspace,
        SendingStatus::Active,
        None,
        (ActorType::PlatformAdmin, Some(user.id)),
    )
    .await?;
    inertia::flash("toast", format!("{} is no longer suspended.", workspace.name))?;

    Ok(redirect!(tenant_pages::show, &workspace))
}
