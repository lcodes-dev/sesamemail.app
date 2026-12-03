use laravel::container::Inject;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{AwsConnection, SendingPolicy, Suppression, SuppressionReason, User, Workspace, WorkspaceMode};
use crate::services::aws::SesGateway;

#[laravel::input]
#[validate(authorize(SendingPolicy::manage, route("workspace")))]
pub struct SuppressAddress {
    #[transform(lowercase)]
    #[validate(required, email, max_length(254))]
    email: String,
}

pub async fn index(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Page> {
    let suppressions = workspace
        .suppressions()
        .order_by(Suppression::created_at.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "suppressions/Index",
        props! {
            suppressions,
            account => account_lists(&workspace, &*ses).await?,
            can_manage => user.can(SendingPolicy::manage, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<SuppressAddress>,
) -> laravel::Result<Redirect> {
    Suppression::add(
        workspace.id,
        &form.email,
        SuppressionReason::Manual,
        "manual",
        Some(user.id),
    )
    .await?;
    inertia::flash("toast", format!("{} won't get email from this workspace.", form.email))?;

    Ok(redirect!(index, &workspace))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    suppression: Suppression,
) -> laravel::Result<Redirect> {
    user.authorize(SendingPolicy::manage, &workspace).await?;

    inertia::flash("toast", format!("{} can get email again.", suppression.email))?;
    suppression.delete().await?;

    Ok(redirect!(index, &workspace))
}

/// A BYO account's own SES list also blocks sends, including direct ones, so its owners should see it.
async fn account_lists(workspace: &Workspace, ses: &dyn SesGateway) -> laravel::Result<Vec<Value>> {
    if workspace.mode != WorkspaceMode::Byo {
        return Ok(Vec::new());
    }
    let Some(connection) = AwsConnection::of_workspace(workspace).await? else {
        return Ok(Vec::new());
    };

    let mut lists = Vec::new();
    for region in connection.sorted_regions().await? {
        let addresses = ses.account_suppressions(&connection.target(&region.region)).await?;
        lists.push(json!({ "region": region.region, "addresses": addresses }));
    }

    Ok(lists)
}
