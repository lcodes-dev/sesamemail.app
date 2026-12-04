use laravel::inertia;
use laravel::prelude::*;
use laravel::url;
use laravel::view::View;

use crate::actions::templates;
use crate::http::handlers;
use crate::models::{Template, TemplateVersion, User, Workspace};

/// Makes a read-only link to the draft that works for a week, for people without a Sesame account.
pub async fn store(
    Authenticated(_): Authenticated<User>,
    workspace: Workspace,
    template: Template,
) -> laravel::Result<Redirect> {
    let draft = templates::current_draft(&template).await?.or_abort(404)?;
    inertia::flash("share_url", url::temporary_signed_route(show, 7.days(), &draft)?)?;

    Ok(redirect!(handlers::templates::show, &workspace, &template))
}

/// Renders for a made-up contact, so a shared link never shows a real contact's data. The page has no scripts, and
/// the email renders in a sandboxed frame under the page's strict policy.
pub async fn show(template_version: TemplateVersion) -> laravel::Result<View> {
    let vars = templates::contact_vars(
        "ana@example.com".into(),
        Some("Ana Lima".into()),
        Default::default(),
        "#",
        "#",
    );
    let rendered = templates::render(&template_version, &vars).map_err(laravel::Error::msg)?;

    Ok(view(
        "preview-share",
        data! {
            subject => rendered.subject,
            html => rendered.html,
            version => template_version.number,
        },
    )
    .with_headers([
        (
            "content-security-policy",
            "default-src 'none'; img-src https: data:; style-src 'unsafe-inline'; frame-ancestors 'none'",
        ),
        ("x-robots-tag", "noindex"),
        ("referrer-policy", "no-referrer"),
    ]))
}
