pub mod aws;

use laravel::config::Section;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::json;

use crate::billing;
use crate::config::Sesame;
use crate::http::handlers::production_access_requests;
use crate::models::{
    AwsConnection, AwsConnectionPolicy, BillingPolicy, Membership, TeamPolicy, User, Workspace, WorkspaceMode,
};

/// The AWS connection with its regions and quotas, and the team.
pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    sesame: Section<Sesame>,
) -> laravel::Result<Page> {
    let connection = match workspace.mode {
        WorkspaceMode::Byo => AwsConnection::of_workspace(&workspace).await?,
        WorkspaceMode::Tenant => None,
    };
    let regions = match &connection {
        Some(connection) => connection.sorted_regions().await?,
        None => Vec::new(),
    };
    let available: Vec<String> = sesame
        .offered_regions()
        .into_iter()
        .filter(|offered| !regions.iter().any(|region| &region.region == offered))
        .collect();
    let team: Vec<_> = workspace
        .memberships()
        .with(Membership::user)
        .order_by(Membership::created_at.asc())
        .get()
        .await?
        .into_iter()
        .map(|membership| {
            json!({
                "id": membership.id,
                "name": membership.user.name,
                "email": membership.user.email,
                "role": membership.role,
                "status": membership.status,
                "you": membership.user_id == user.id,
            })
        })
        .collect();
    let billing = match user.can(BillingPolicy::manage, &workspace).await? {
        true => billing::summary(&workspace).await?,
        false => None,
    };
    let can_manage_aws = user.can(AwsConnectionPolicy::manage, &workspace).await?;
    let draft = match can_manage_aws {
        true => Some(production_access_requests::draft(&workspace).await?),
        false => None,
    };

    Ok(inertia::render(
        "settings/Show",
        props! {
            connection,
            regions,
            available,
            team,
            draft,
            billing,
            can_manage_aws,
            can_manage_team => user.can(TeamPolicy::manage, &workspace).await?,
        },
    ))
}
