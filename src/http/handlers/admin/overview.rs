use laravel::inertia::{self, Page, props};

use crate::models::{User, Workspace};

pub async fn show() -> laravel::Result<Page> {
    Ok(inertia::render(
        "admin/Overview",
        props! {
            workspaces => Workspace::query().count().await?,
            users => User::query().count().await?,
        },
    ))
}
