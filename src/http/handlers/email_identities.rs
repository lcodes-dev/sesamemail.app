use laravel::prelude::*;

use crate::actions;
use crate::http::handlers::identities;
use crate::models::{IdentityKind, IdentityPolicy, User, Workspace, WorkspaceRegion, WorkspaceRegionStatus};

#[laravel::input]
#[validate(authorize(IdentityPolicy::manage, route("workspace")))]
pub struct AddEmailIdentity {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
    #[validate(
        required,
        exists(
            WorkspaceRegion::region,
            filter = WorkspaceRegion::workspace_id.eq(route::<Workspace>("workspace"))
                & WorkspaceRegion::status.eq(WorkspaceRegionStatus::Active)
        )
    )]
    region: String,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<AddEmailIdentity>,
) -> laravel::Result<Redirect> {
    let identity = actions::identities::add(&user, &workspace, IdentityKind::Email, &form.email, &form.region).await?;

    Ok(redirect!(identities::show, &workspace, &identity))
}
