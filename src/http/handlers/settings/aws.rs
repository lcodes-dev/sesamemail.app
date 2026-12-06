use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::models::{AwsConnection, AwsConnectionPolicy, ConnectionRegionPolicy, User, Workspace};

pub async fn show(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    let connection = AwsConnection::of_workspace(&workspace).await?;
    let regions = match &connection {
        Some(connection) => connection.sorted_regions().await?,
        None => Vec::new(),
    };

    Ok(inertia::render(
        "settings/Aws",
        props! {
            external_id => connection
                .as_ref()
                .and_then(|connection| connection.external_id.as_deref().map(ToString::to_string)),
            connection,
            regions,
            can_request => user.can(ConnectionRegionPolicy::request_access, &workspace).await?,
        },
    ))
}
