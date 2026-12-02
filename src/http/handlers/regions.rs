use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::models::{AwsConnection, ConnectionRegion, ConnectionRegionPolicy, Identity, User, Workspace};

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let connection = AwsConnection::of_workspace(&workspace).await?;
    let regions = match &connection {
        Some(connection) => {
            connection
                .regions()
                .order_by(ConnectionRegion::region.asc())
                .get()
                .await?
        }
        None => Vec::new(),
    };
    let identity_regions = workspace.identities().pluck(Identity::region).await?;

    Ok(inertia::render(
        "regions/Index",
        props! {
            connected => connection.is_some(),
            account_id => connection.and_then(|connection| connection.account_id),
            regions,
            identity_regions,
            can_request => user.can(ConnectionRegionPolicy::request_access, &workspace).await?,
        },
    ))
}
