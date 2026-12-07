pub mod approvals;
pub mod preview_shares;
pub mod test_sends;

use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::time::Timestamp;
use serde::{Deserialize, Serialize};

use crate::actions::templates::{self, Author, Draft};
use crate::mcp;
use crate::models::{
    MarketingPolicy, PersonalAccessToken, Template, TemplateAsset, TemplateKind, TemplateVersion, User, Workspace,
};

#[laravel::input]
#[validate(authorize(MarketingPolicy::edit, route("workspace")))]
pub struct NewTemplate {
    #[validate(required, max_length(255))]
    name: String,
    kind: TemplateKind,
}

#[laravel::input]
#[validate(authorize(MarketingPolicy::edit, route("workspace")))]
pub struct SaveVersion {
    #[validate(required, max_length(998))]
    subject: String,
    #[validate(required, max_length(1_000_000))]
    html: String,
    #[validate(max_length(1_000_000))]
    text: Option<String>,
    #[validate(max_length(1000))]
    note: Option<String>,
}

/// Whose data the preview shows: a typical contact, or one with every field empty.
#[derive(Clone, Copy, Default, PartialEq, Serialize, Deserialize, Enum)]
#[serde(rename_all = "snake_case")]
pub enum Sample {
    #[default]
    Typical,
    Missing,
}

#[laravel::query]
pub struct PreviewOptions {
    #[default]
    sample: Sample,
}

#[derive(Serialize, db::FromRow)]
pub struct Row {
    id: Uuid,
    name: String,
    slug: String,
    kind: TemplateKind,
    draft_number: Option<i32>,
    approved_number: Option<i32>,
    updated_at: Timestamp,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let workspace_id = workspace.id;
    let templates = db::query!(
        "SELECT templates.id, templates.name, templates.slug, templates.kind, templates.updated_at,
                draft.number AS draft_number, approved.number AS approved_number
         FROM templates
         LEFT JOIN template_versions draft ON draft.id = templates.draft_version_id
         LEFT JOIN template_versions approved ON approved.id = templates.approved_version_id
         WHERE templates.workspace_id = {workspace_id}
         ORDER BY templates.name"
    )
    .select_as::<Row>()
    .await?;

    Ok(inertia::render(
        "templates/Index",
        props! {
            templates,
            can_edit => user.can(MarketingPolicy::edit, &workspace).await?,
            ai => mcp::panel(&user, &workspace).await?,
        },
    ))
}

pub async fn show(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    template: Template,
    Query(options): Query<PreviewOptions>,
) -> laravel::Result<Page> {
    let draft = templates::current_draft(&template).await?;
    let (preview, missing) = match &draft {
        Some(draft) if options.sample == Sample::Missing => (
            Some(templates::render(draft, &templates::blank_vars())),
            templates::missing_fields(&workspace, draft).await?,
        ),
        Some(draft) => (
            Some(templates::render(draft, &templates::sample_vars(&workspace).await?)),
            Vec::new(),
        ),
        None => (None, Vec::new()),
    };
    let versions = template
        .versions()
        .order_by(TemplateVersion::number.desc())
        .with((
            TemplateVersion::author,
            TemplateVersion::token.with(PersonalAccessToken::oauth_client),
        ))
        .get()
        .await?;

    let mut assets = Vec::new();
    for asset in workspace
        .template_assets()
        .order_by(TemplateAsset::created_at.desc())
        .get()
        .await?
    {
        assets.push(serde_json::json!({ "id": asset.id, "filename": asset.filename, "url": asset.url().await?, "bytes": asset.bytes }));
    }

    Ok(inertia::render(
        "templates/Show",
        props! {
            assets,
            preview => preview.map(|rendered| match rendered {
                Ok(rendered) => serde_json::json!({ "subject": rendered.subject, "html": rendered.html, "text": rendered.text }),
                Err(error) => serde_json::json!({ "error": error }),
            }),
            sample => options.sample,
            missing,
            draft,
            versions,
            template,
            can_edit => user.can(MarketingPolicy::edit, &workspace).await?,
            can_approve => user.can(MarketingPolicy::launch, &workspace).await?,
            ai => mcp::panel(&user, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<NewTemplate>,
) -> laravel::Result<Redirect> {
    let mut template = create!(Template {
        workspace_id: workspace.id,
        slug: templates::unique_slug(&workspace, &form.name).await?,
        name: form.name,
        kind: form.kind,
    })
    .await?;
    templates::save(&mut template, starter(form.kind), Some(Author::Person(&user))).await?;

    Ok(redirect!(show, &workspace, &template))
}

pub async fn update(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut template: Template,
    Valid(form): Valid<SaveVersion>,
) -> laravel::Result<Redirect> {
    let draft = Draft {
        subject: form.subject,
        html: form.html,
        text: form.text.filter(|text| !text.trim().is_empty()),
        note: form.note,
    };
    let version = templates::save(&mut template, draft, Some(Author::Person(&user))).await?;
    inertia::flash("toast", format!("Saved as v{}.", version.number))?;

    Ok(redirect!(show, &workspace, &template))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    template: Template,
) -> laravel::Result<Redirect> {
    user.authorize(MarketingPolicy::edit, &workspace).await?;

    let name = template.name.clone();
    template.delete().await?;
    inertia::flash("toast", format!("{name} deleted."))?;

    Ok(redirect!(index, &workspace))
}

fn starter(kind: TemplateKind) -> Draft {
    let footer = match kind {
        TemplateKind::Marketing => "\n<p><a href=\"{{ unsubscribe_url }}\">Unsubscribe</a></p>",
        TemplateKind::Transactional => "",
    };

    Draft {
        subject: "Hello {{ first_name | default(\"there\") }}".into(),
        html: format!("<p>Hi {{{{ first_name | default(\"there\") }}}},</p>\n<p>Write your email here.</p>{footer}\n"),
        text: None,
        note: None,
    }
}
