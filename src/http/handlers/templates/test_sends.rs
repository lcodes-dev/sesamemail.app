use laravel::inertia;
use laravel::prelude::*;

use crate::actions::sending::{self, Origin, Outgoing, SendError};
use crate::actions::templates;
use crate::http::handlers::templates::show;
use crate::models::{Identity, IdentityKind, IdentityStatus, MarketingPolicy, Payload, Template, User, Workspace};

/// Sends the draft to the member, as the typical contact, through the same pipeline as every other send.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    template: Template,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::edit, &workspace).await?;

    let toast = match test_send(&user, &workspace, &template).await? {
        Ok(()) => format!("Test sent to {}.", user.email),
        Err(reason) => format!("The test wasn't sent: {reason}"),
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(show, &workspace, &template))
}

async fn test_send(user: &User, workspace: &Workspace, template: &Template) -> laravel::Result<Result<(), String>> {
    let Some(identity) = workspace
        .identities()
        .filter(Identity::status.eq(IdentityStatus::Verified))
        .order_by(Identity::created_at.asc())
        .first()
        .await?
    else {
        return Ok(Err("verify a sender first.".into()));
    };
    let Some(draft) = templates::current_draft(template).await? else {
        return Ok(Err("the template has no version yet.".into()));
    };
    let rendered = match templates::render(&draft, &templates::sample_vars(workspace).await?) {
        Ok(rendered) => rendered,
        Err(error) => return Ok(Err(error)),
    };
    let from = match identity.kind {
        IdentityKind::Email => identity.name.clone(),
        IdentityKind::Domain => format!("test@{}", identity.name),
    };
    let outgoing = Outgoing {
        payload: Payload {
            from,
            to: vec![user.email.clone()],
            subject: format!("[Test] {}", rendered.subject),
            html: Some(rendered.html),
            text: rendered.text,
            ..Payload::default()
        },
        region: Some(identity.region.clone()),
        client_ref: None,
    };

    match sending::admit(workspace, Origin::Test, outgoing, None).await {
        Ok(_) => Ok(Ok(())),
        Err(error) => match error.downcast_ref::<SendError>() {
            Some(refused) => Ok(Err(refused.to_string())),
            None => Err(error),
        },
    }
}
