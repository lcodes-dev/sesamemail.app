use std::collections::HashSet;

use laravel::container::Inject;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::task;
use serde::Serialize;

use crate::models::{AwsConnection, ConnectionRegion, Identity, SendingPolicy, User, WiringStatus, Workspace};
use crate::onboarding::Onboarding;
use crate::services::aws::{AccessDenied, AwsIdentity, ListedIdentity, SesGateway};

#[derive(Serialize)]
struct RegionIdentities {
    region: String,
    /// What's in SES that Sesame doesn't manage yet.
    identities: Vec<ListedIdentity>,
    error: Option<String>,
}

/// The identities already in the connected account that Sesame could import. Importing one never changes it in AWS.
pub async fn index(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    ses: Inject<dyn SesGateway>,
    identity: Inject<dyn AwsIdentity>,
) -> laravel::Result<Page> {
    user.authorize(SendingPolicy::manage, &workspace).await?;
    let Some(connection) = AwsConnection::of_workspace(&workspace).await? else {
        return Err(laravel::abort(404));
    };

    let regions = workspace
        .regions()
        .filter(ConnectionRegion::wiring_status.eq(WiringStatus::Ready))
        .order_by(ConnectionRegion::region.asc())
        .pluck(ConnectionRegion::region)
        .await?;
    let regions = task::map(regions, 4, async |region| importable(&*ses, &connection, region).await).await?;
    let update_permissions_url = Onboarding::of_server(&*identity)
        .await?
        .and_then(|onboarding| onboarding.update_permissions_url(&connection));

    Ok(inertia::render(
        "identities/Import",
        props! { regions, update_permissions_url },
    ))
}

async fn importable(
    ses: &dyn SesGateway,
    connection: &AwsConnection,
    region: String,
) -> laravel::Result<RegionIdentities> {
    let listed = match ses.email_identities(&connection.target(&region)).await {
        Ok(listed) => listed,
        Err(error) if error.is::<AccessDenied>() => {
            return Ok(RegionIdentities {
                region,
                identities: Vec::new(),
                error: Some("Sesame isn't allowed to list identities yet. Update its permissions first.".to_owned()),
            });
        }
        Err(error) => return Err(error),
    };
    let managed: HashSet<String> = Identity::query()
        .filter(Identity::aws_connection_id.eq(connection.id) & Identity::region.eq(&region))
        .pluck(Identity::name)
        .await?
        .into_iter()
        .collect();

    Ok(RegionIdentities {
        identities: listed
            .into_iter()
            .filter(|identity| !managed.contains(&identity.name))
            .collect(),
        region,
        error: None,
    })
}
