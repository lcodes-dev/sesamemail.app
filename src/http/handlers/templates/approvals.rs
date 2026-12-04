use laravel::inertia;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::invalid;

use crate::actions::templates;
use crate::http::handlers::templates as template_pages;
use crate::models::{MarketingPolicy, Template, TemplateVersion, User, Workspace};

#[laravel::input]
#[validate(authorize(MarketingPolicy::launch, route("workspace")))]
pub struct Approve {
    version_id: Uuid,
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut template: Template,
    Valid(form): Valid<Approve>,
) -> laravel::Result<Redirect> {
    let Some(version) = template
        .versions()
        .filter(TemplateVersion::id.eq(form.version_id))
        .first()
        .await?
    else {
        invalid!(version_id => "That version isn't one of this template's.");
    };
    if version.has_errors() {
        invalid!(version_id => "Fix the errors to approve this version.");
    }

    templates::approve(&mut template, &version, &user).await?;
    inertia::flash("toast", format!("v{} approved.", version.number))?;

    Ok(redirect!(template_pages::show, &workspace, &template))
}
