use std::collections::HashMap;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::models::{
    AwsConnection, AwsConnectionPolicy, ConnectionRegionPolicy, Identity, User, Workspace, WorkspaceMode,
};

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    if workspace.mode != WorkspaceMode::Byo {
        return Err(laravel::abort(404));
    }

    let connection = AwsConnection::of_workspace(&workspace).await?;
    let regions = match &connection {
        Some(connection) => connection.sorted_regions().await?,
        None => Vec::new(),
    };
    let mut identities: HashMap<String, usize> = HashMap::new();
    for region in workspace.identities().pluck(Identity::region).await? {
        *identities.entry(region).or_default() += 1;
    }

    Ok(inertia::render(
        "regions/Index",
        props! {
            connected => connection.is_some(),
            account_id => connection.and_then(|connection| connection.account_id),
            regions,
            identities,
            can_manage => user.can(AwsConnectionPolicy::manage, &workspace).await?,
            can_request => user.can(ConnectionRegionPolicy::request_access, &workspace).await?,
        },
    ))
}
