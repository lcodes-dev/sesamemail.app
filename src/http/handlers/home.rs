use laravel::prelude::*;

use crate::http::handlers::{admin, dashboard};
use crate::models::{Membership, MembershipStatus, User, Workspace};

#[laravel::auth::page(home)]
pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Redirect> {
    let workspace = Workspace::query()
        .has_where(
            Workspace::memberships,
            Membership::user_id.eq(user.id) & Membership::status.eq(MembershipStatus::Active),
        )
        .order_by(Workspace::name.asc())
        .first()
        .await?;

    match workspace {
        Some(workspace) => Ok(redirect!(dashboard::show, &workspace)),
        None if user.platform_role.is_some() => Ok(redirect!(admin::overview::show)),
        None => laravel::abort!(404),
    }
}
