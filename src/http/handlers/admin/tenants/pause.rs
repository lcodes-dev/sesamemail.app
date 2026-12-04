use laravel::inertia;
use laravel::prelude::*;

use crate::actions::tenants;
use crate::http::handlers::admin::tenants as tenant_pages;
use crate::models::{ActorType, PlatformPolicy, SendingStatus, User, Workspace};

#[laravel::input]
#[validate(authorize(PlatformPolicy::handle_tenants))]
pub struct Pause {
    #[validate(required, max_length(500))]
    note: String,
}

/// Mail stays accepted and is held until the tenant is resumed.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    mut workspace: Workspace,
    Valid(form): Valid<Pause>,
) -> laravel::Result<Redirect> {
    tenants::change_status(
        &mut workspace,
        SendingStatus::Paused,
        Some(form.note),
        (ActorType::PlatformAdmin, Some(user.id)),
    )
    .await?;
    inertia::flash("toast", format!("{} is paused.", workspace.name))?;

    Ok(redirect!(tenant_pages::show, &workspace))
}

pub async fn destroy(Authenticated(user): Authenticated<User>, mut workspace: Workspace) -> laravel::Result<Redirect> {
    user.authorize(PlatformPolicy::handle_tenants, ()).await?;

    tenants::change_status(
        &mut workspace,
        SendingStatus::Active,
        None,
        (ActorType::PlatformAdmin, Some(user.id)),
    )
    .await?;
    inertia::flash("toast", format!("{} is sending again.", workspace.name))?;

    Ok(redirect!(tenant_pages::show, &workspace))
}
