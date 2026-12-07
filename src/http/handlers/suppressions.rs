use laravel::container::Inject;
use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::Serialize;
use serde_json::{Value, json};

use crate::http::handlers::contact_lists;
use crate::models::{
    AwsConnection, MarketingPolicy, Origin, Suppression, SuppressionReason, User, Workspace, WorkspaceMode,
};
use crate::services::aws::SesGateway;

#[laravel::input]
#[validate(authorize(MarketingPolicy::manage, route("workspace")))]
pub struct SuppressAddress {
    #[transform(lowercase)]
    #[validate(required.message("Enter the address to suppress."), email, max_length(254))]
    email: String,
    #[validate(max_length(500))]
    note: Option<String>,
}

/// A suppressed address with how it got there: the email that bounced or was reported, or who added it.
#[derive(Serialize, db::FromRow)]
struct Row {
    id: Uuid,
    email: String,
    reason: SuppressionReason,
    detail: Option<String>,
    source_email: Option<String>,
    added_by: Option<String>,
    note: Option<String>,
    created_at: Timestamp,
}

pub async fn index(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    ses: Inject<dyn SesGateway>,
) -> laravel::Result<Page> {
    let workspace_id = workspace.id;
    let suppressions = db::query!(
        "SELECT suppressions.id, suppressions.email, suppressions.reason, suppressions.detail, suppressions.note,
                suppressions.created_at, COALESCE(campaigns.name, messages.client_ref) AS source_email,
                users.name AS added_by
         FROM suppressions
         LEFT JOIN email_events ON email_events.id = suppressions.email_event_id
         LEFT JOIN campaigns ON campaigns.id = email_events.campaign_id
         LEFT JOIN messages ON messages.id = email_events.message_id
         LEFT JOIN users ON users.id = suppressions.created_by
         WHERE suppressions.workspace_id = {workspace_id}
         ORDER BY suppressions.created_at DESC"
    )
    .select_as::<Row>()
    .await?;

    Ok(inertia::render(
        "suppressions/Index",
        props! {
            tabs => contact_lists::tabs(&workspace).await?,
            suppressions,
            account => account_lists(&workspace, &*ses).await?,
            can_manage => user.can(MarketingPolicy::manage, &workspace).await?,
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
        Origin {
            created_by: Some(user.id),
            note: form.note.filter(|note| !note.trim().is_empty()),
            ..Origin::default()
        },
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
    user.authorize(MarketingPolicy::manage, &workspace).await?;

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
