use laravel::container::Inject;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::models::{AwsConnection, AwsConnectionPolicy, User, Workspace};
use crate::onboarding::Onboarding;
use crate::services::aws::AwsIdentity;

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Inject<dyn AwsIdentity>,
) -> laravel::Result<Page> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    let connection = AwsConnection::of_workspace(&workspace).await?;
    let regions = match &connection {
        Some(connection) => connection.sorted_regions().await?,
        None => Vec::new(),
    };

    let update_permissions_url = match (&connection, Onboarding::of_server(&*identity).await?) {
        (Some(connection), Some(onboarding)) if connection.permissions_outdated() => connection
            .stack_id
            .as_deref()
            .map(|stack_id| onboarding.update_url(stack_id)),
        _ => None,
    };

    Ok(inertia::render(
        "settings/Aws",
        props! {
            external_id => connection
                .as_ref()
                .and_then(|connection| connection.external_id.as_deref().map(ToString::to_string)),
            update_permissions_url,
            connection,
            regions,
        },
    ))
}
