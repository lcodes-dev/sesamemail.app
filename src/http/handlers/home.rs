use laravel::inertia::{self, props};
use laravel::prelude::*;

use crate::http::handlers::{admin, dashboard};
use crate::models::{User, Workspace};

#[laravel::auth::page(home)]
pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Response> {
    if let Some(workspace) = Workspace::of_member(&user).first().await? {
        return Ok(redirect!(dashboard::show, &workspace).into_response());
    }

    if user.platform_role.is_some() {
        return Ok(redirect!(admin::overview::show).into_response());
    }

    Ok(inertia::render("NoWorkspace", props! {}).into_response())
}
