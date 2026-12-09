use laravel::http::{Next, middleware};
use laravel::inertia;
use laravel::prelude::*;
use serde_json::json;

use crate::billing;
use crate::models::{ApiKey, BillingPolicy, Feature, User, Workspace};

/// Lists, contacts and campaigns need the Marketing add-on; the page offers to add it.
#[middleware]
pub async fn require_marketing(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    require(Feature::Marketing, &user, &workspace, request, next).await
}

/// Inboxes need the Inbox add-on.
#[middleware]
pub async fn require_mailboxes(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    require(Feature::Mailboxes, &user, &workspace, request, next).await
}

async fn require(
    feature: Feature,
    user: &User,
    workspace: &Workspace,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    if billing::has(workspace, feature).await? {
        return Ok(next.run(request).await);
    }

    Ok(inertia::render(
        "PlanRequired",
        inertia::props! {
            feature,
            billing => billing::summary(workspace).await?,
            can_manage_billing => user.can(BillingPolicy::manage, workspace).await?,
        },
    )
    .into_response())
}

#[middleware]
pub async fn require_marketing_api(
    Authenticated(key): Authenticated<ApiKey>,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    let workspace = Workspace::find_or_fail(key.workspace_id).await?;
    if billing::has(&workspace, Feature::Marketing).await? {
        return Ok(next.run(request).await);
    }

    let error = json!({ "error": {
        "code": "plan_required",
        "message": billing::MARKETING_REQUIRED,
        "details": { "feature": Feature::Marketing },
    }});

    Ok((StatusCode::PAYMENT_REQUIRED, Json(error)).into_response())
}
