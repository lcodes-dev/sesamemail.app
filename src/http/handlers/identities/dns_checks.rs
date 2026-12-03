use laravel::inertia;
use laravel::prelude::*;
use laravel::workflow::{self, Resumed};

use crate::actions;
use crate::http::handlers::identities;
use crate::models::{Identity, IdentityPolicy, IdentityStatus, User, Workspace};
use crate::workflows::check_now;

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut identity: Identity,
) -> laravel::Result<Redirect> {
    user.authorize(IdentityPolicy::manage, &workspace).await?;

    let toast = match identity.status {
        IdentityStatus::Verified => "Already verified.",
        IdentityStatus::Failed => {
            actions::identities::restart(&mut identity).await?;
            "Checking again…"
        }
        IdentityStatus::Pending | IdentityStatus::Verifying => {
            if workflow::resume(check_now(identity.id), ()).await? == Resumed::NotFound {
                actions::identities::restart(&mut identity).await?;
            }
            "Checking DNS…"
        }
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(identities::show, &workspace, &identity))
}
