use laravel::inertia;
use laravel::prelude::*;
use laravel::validation::invalid;

use crate::actions;
use crate::http::handlers::identities;
use crate::models::{Identity, IdentityKind, IdentityStatus, SendingPolicy, User, Workspace};
use crate::services::aws::SesGateway;

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;
    if identity.kind != IdentityKind::Domain || identity.receiving || identity.status != IdentityStatus::Verified {
        invalid!(identity => "Only a verified domain can receive email.");
    }

    actions::identities::receive(&user, &workspace, &identity, &*ses).await?;
    inertia::flash("toast", format!("Setting up receiving for {}…", identity.name))?;

    Ok(redirect!(identities::index, &workspace))
}
