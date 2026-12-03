use laravel::container::Inject;
use laravel::inertia;
use laravel::prelude::*;

use crate::actions;
use crate::http::handlers::identities;
use crate::models::{Identity, IdentityKind, IdentityPolicy, IdentityStatus, User, Workspace};
use crate::services::aws::SesGateway;

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut identity: Identity,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Redirect> {
    user.authorize(IdentityPolicy::manage, &workspace).await?;
    if identity.kind != IdentityKind::Email || identity.status == IdentityStatus::Verified {
        return Err(laravel::abort(404));
    }

    actions::identities::resend(&mut identity, &*ses).await?;
    inertia::flash(
        "toast",
        format!("AWS sent a new verification email to {}.", identity.name),
    )?;

    Ok(redirect!(identities::show, &workspace, &identity))
}
