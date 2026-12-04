use laravel::axum::http::request::Parts;
use laravel::context::Context;
use laravel::model::create;
use laravel::prelude::*;
use rmcp::handler::server::tool::{Extension, IntoCallToolResult, ToolCallContext};
use rmcp::handler::server::wrapper::Parameters;
use rmcp::model::{CallToolRequestParams, CallToolResponse, CallToolResult, ContentBlock};
use rmcp::schemars::JsonSchema;
use rmcp::service::RequestContext;
use rmcp::{ErrorData, RoleServer, ServerHandler, tool, tool_handler, tool_router};
use serde::Deserialize;
use serde_json::json;

use crate::actions::templates::{self, Author, BUILT_IN, Draft};
use crate::http::handlers;
use crate::models::{
    Ability, Contact, MarketingPolicy, McpCall, PersonalAccessToken, Template, TemplateAsset, TemplateKind,
    TemplateVersion, User, Workspace,
};

#[derive(Clone)]
pub struct Tools;

type Reply = Result<CallToolResult, Failure>;

/// What the AI sees when a call can't go through: a reason it can act on, never internals.
pub struct Failure(String);

impl From<laravel::Error> for Failure {
    fn from(error: laravel::Error) -> Self {
        tracing::error!(%error, "MCP tool failed");
        Failure("Something went wrong on Sesame's side. Try again in a moment.".into())
    }
}

impl IntoCallToolResult for Failure {
    fn into_call_tool_result(self) -> Result<CallToolResponse, ErrorData> {
        Ok(CallToolResult::error(vec![ContentBlock::text(self.0)]).into())
    }
}

fn refuse(reason: impl Into<String>) -> Reply {
    Err(Failure(reason.into()))
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct InWorkspace {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct TemplateRef {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// The template's slug, from list_templates.
    template: String,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct NewTemplate {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// What people in Sesame call it, such as "Spring sale".
    name: String,
    /// "marketing" for campaigns to lists, "transactional" for one-off emails an app sends.
    #[schemars(with = "String")]
    kind: TemplateKind,
    #[serde(flatten)]
    content: Content,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct Edit {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// The template's slug, from list_templates.
    template: String,
    #[serde(flatten)]
    content: Content,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct Content {
    /// The subject line. MiniJinja, like the body: {{ first_name }}.
    subject: String,
    /// The HTML body. Marketing emails need an {{ unsubscribe_url }} link.
    html: String,
    /// An optional plain-text body.
    text: Option<String>,
    /// What was asked for, in a sentence. People see it next to the version in Sesame.
    note: Option<String>,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct Preview {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// The template's slug, from list_templates.
    template: String,
    /// Render for this contact's email address instead of the sample contact.
    contact: Option<String>,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct LintRequest {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// The template's slug, from list_templates.
    template: String,
    /// Content to check before saving it. Leave it out to check the current draft.
    #[serde(flatten)]
    content: Option<Content>,
}

#[derive(Deserialize, JsonSchema)]
#[schemars(crate = "rmcp::schemars")]
pub struct Upload {
    /// The workspace's slug, from list_workspaces. Leave it out when the token only reaches one workspace.
    workspace: Option<String>,
    /// The image's file name, such as "hero.png".
    filename: String,
    /// The image file, base64-encoded. PNG, JPEG, GIF or WebP, up to 5 MB.
    data: String,
}

/// Matches the limit on images uploaded in Sesame.
const MAX_IMAGE_BYTES: usize = 5 * 1024 * 1024;

#[tool_router]
impl Tools {
    #[tool(description = "List the Sesame workspaces this token can reach.")]
    async fn list_workspaces(&self, Extension(token): Extension<PersonalAccessToken>) -> Reply {
        let mut query = Workspace::of_member(&owner(&token).await?);
        if let Some(id) = token.workspace_id {
            query = query.filter(Workspace::id.eq(id));
        }
        let workspaces: Vec<_> = query
            .get()
            .await?
            .into_iter()
            .map(|workspace| json!({ "slug": workspace.slug, "name": workspace.name }))
            .collect();
        McpCall::record(
            &token,
            None,
            "list_workspaces",
            format!("{} workspaces", workspaces.len()),
        )
        .await?;

        Ok(CallToolResult::structured(json!({ "workspaces": workspaces })))
    }

    #[tool(description = "List a workspace's email templates with their draft and approved version numbers.")]
    async fn list_templates(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<InWorkspace>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let mut list = Vec::new();
        for template in workspace.templates().order_by(Template::name.asc()).get().await? {
            let (draft, approved) = versions(&template).await?;
            list.push(json!({
                "slug": template.slug,
                "name": template.name,
                "kind": template.kind,
                "draft_version": draft.map(|version| version.number),
                "approved_version": approved.map(|version| version.number),
            }));
        }
        McpCall::record(
            &token,
            Some(&workspace),
            "list_templates",
            format!("{} templates", list.len()),
        )
        .await?;

        Ok(CallToolResult::structured(json!({ "templates": list })))
    }

    #[tool(description = "Get a template's current draft and its approved version: subject, HTML, text and lint.")]
    async fn get_template(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<TemplateRef>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let Some(template) = workspace
            .templates()
            .filter(Template::slug.eq(&args.template))
            .first()
            .await?
        else {
            return refuse(format!(
                "There's no template \"{}\". list_templates shows the slugs.",
                args.template
            ));
        };
        let (draft, approved) = versions(&template).await?;
        McpCall::record(&token, Some(&workspace), "get_template", &template.slug).await?;

        Ok(CallToolResult::structured(json!({
            "slug": template.slug,
            "name": template.name,
            "kind": template.kind,
            "draft": draft,
            "approved": approved,
        })))
    }

    #[tool(
        description = "List the variables a template can use: contact attributes this workspace has, plus the built-in ones."
    )]
    async fn list_variables(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<InWorkspace>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let attributes = templates::attribute_keys(workspace.id).await?;
        McpCall::record(
            &token,
            Some(&workspace),
            "list_variables",
            format!("{} attributes", attributes.len()),
        )
        .await?;

        Ok(CallToolResult::structured(
            json!({ "built_in": BUILT_IN, "attributes": attributes }),
        ))
    }

    #[tool(
        description = "Create a template with its first version. A person approves it in Sesame before it can be sent."
    )]
    async fn create_template(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<NewTemplate>,
    ) -> Reply {
        let workspace = editable(&token, args.workspace.as_deref()).await?;
        let mut template = create!(Template {
            workspace_id: workspace.id,
            slug: templates::unique_slug(&workspace, &args.name).await?,
            name: args.name,
            kind: args.kind,
        })
        .await?;
        let version = templates::save(&mut template, args.content.into(), Some(Author::Harness(&token))).await?;
        McpCall::record(
            &token,
            Some(&workspace),
            "create_template",
            format!("{} → v1", template.slug),
        )
        .await?;

        saved(&workspace, &template, &version)
    }

    #[tool(description = "Save new content as the template's next draft version. Earlier versions are kept.")]
    async fn update_template(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<Edit>,
    ) -> Reply {
        let workspace = editable(&token, args.workspace.as_deref()).await?;
        let mut template = find(&workspace, &args.template).await?;
        let version = templates::save(&mut template, args.content.into(), Some(Author::Harness(&token))).await?;
        McpCall::record(
            &token,
            Some(&workspace),
            "update_template",
            format!("{} → v{}", template.slug, version.number),
        )
        .await?;

        saved(&workspace, &template, &version)
    }

    #[tool(description = "Render the template's draft for the sample contact, or for one contact by email address.")]
    async fn render_preview(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<Preview>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let template = find(&workspace, &args.template).await?;
        let Some(draft) = templates::current_draft(&template).await? else {
            return refuse("This template has no version yet.");
        };
        let vars = match &args.contact {
            Some(email) => {
                let Some(contact) = workspace
                    .contacts()
                    .filter(Contact::email.eq(email.to_lowercase()))
                    .first()
                    .await?
                else {
                    return refuse(format!("No contact has the address {email}."));
                };
                templates::contact_vars(contact.email, contact.name, contact.attributes.0, "#", "#")
            }
            None => templates::sample_vars(&workspace).await?,
        };
        let rendered = match templates::render(&draft, &vars) {
            Ok(rendered) => rendered,
            Err(error) => return refuse(format!("v{} doesn't render. {error}", draft.number)),
        };
        McpCall::record(
            &token,
            Some(&workspace),
            "render_preview",
            format!("{} v{}", template.slug, draft.number),
        )
        .await?;

        Ok(CallToolResult::structured(json!({
            "version": draft.number,
            "subject": rendered.subject,
            "html": rendered.html,
            "text": rendered.text,
        })))
    }

    #[tool(description = "Check a template for problems: errors block approval, warnings are worth fixing.")]
    async fn lint_template(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<LintRequest>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let template = find(&workspace, &args.template).await?;
        let issues = match args.content {
            Some(content) => {
                templates::lint(&template, &content.subject, &content.html, content.text.as_deref()).await?
            }
            None => match templates::current_draft(&template).await? {
                Some(draft) => draft.lint.0,
                None => return refuse("This template has no version yet."),
            },
        };
        McpCall::record(
            &token,
            Some(&workspace),
            "lint_template",
            match issues.len() {
                0 => "no issues".to_owned(),
                1 => "1 issue".to_owned(),
                n => format!("{n} issues"),
            },
        )
        .await?;

        Ok(CallToolResult::structured(json!({ "issues": issues })))
    }

    #[tool(description = "Upload an image for templates and get the public URL to put in an <img> tag.")]
    async fn upload_asset(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<Upload>,
    ) -> Reply {
        let workspace = editable(&token, args.workspace.as_deref()).await?;
        let data = args.data.rsplit(',').next().unwrap_or_default();
        let Some(bytes) = decode_base64(data) else {
            return refuse("data isn't valid base64.");
        };
        if bytes.len() > MAX_IMAGE_BYTES {
            return refuse("Images can be up to 5 MB.");
        }
        let Some(content_type) = image_type(&bytes) else {
            return refuse("Upload a PNG, JPEG, GIF or WebP image.");
        };
        let asset = templates::store_asset(&workspace, &args.filename, content_type, bytes, token.user_id).await?;
        McpCall::record(&token, Some(&workspace), "upload_asset", &asset.filename).await?;

        Ok(CallToolResult::structured(
            json!({ "url": asset.url().await?, "bytes": asset.bytes }),
        ))
    }

    #[tool(
        description = "Get the link to the template's page in Sesame, where a person sees the live preview and approves it."
    )]
    async fn get_preview_url(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<TemplateRef>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let template = find(&workspace, &args.template).await?;
        McpCall::record(&token, Some(&workspace), "get_preview_url", &template.slug).await?;

        Ok(CallToolResult::structured(
            json!({ "url": route!(handlers::templates::show, &workspace, &template)? }),
        ))
    }

    #[tool(description = "List the images uploaded for this workspace's templates, with the URLs to use in HTML.")]
    async fn list_assets(
        &self,
        Extension(token): Extension<PersonalAccessToken>,
        Parameters(args): Parameters<InWorkspace>,
    ) -> Reply {
        let workspace = workspace(&token, args.workspace.as_deref()).await?;
        let mut assets = Vec::new();
        for asset in workspace
            .template_assets()
            .order_by(TemplateAsset::created_at.desc())
            .get()
            .await?
        {
            assets.push(json!({ "filename": asset.filename, "url": asset.url().await?, "bytes": asset.bytes }));
        }
        McpCall::record(
            &token,
            Some(&workspace),
            "list_assets",
            format!("{} images", assets.len()),
        )
        .await?;

        Ok(CallToolResult::structured(json!({ "assets": assets })))
    }
}

#[tool_handler(
    name = "sesame",
    instructions = "Create and edit Sesame email templates. Saving makes a new draft version; a person approves it in Sesame before any campaign can send it."
)]
impl ServerHandler for Tools {
    async fn call_tool(
        &self,
        request: CallToolRequestParams,
        mut context: RequestContext<RoleServer>,
    ) -> Result<CallToolResponse, ErrorData> {
        let parts = context.extensions.get::<Parts>();
        let (Some(app), Some(token)) = (
            parts.and_then(|parts| parts.extensions.get::<Context>()).cloned(),
            parts
                .and_then(|parts| parts.extensions.get::<PersonalAccessToken>())
                .cloned(),
        ) else {
            return Err(ErrorData::internal_error("the request lost its context", None));
        };
        context.extensions.insert(token);

        app.scope(Self::tool_router().call(ToolCallContext::new(self, request, context)))
            .await
    }
}

async fn owner(token: &PersonalAccessToken) -> laravel::Result<User> {
    token.user().first_or_fail().await
}

/// The workspace a call is about: the one named, among those the token reaches and its owner still belongs to.
async fn workspace(token: &PersonalAccessToken, slug: Option<&str>) -> Result<Workspace, Failure> {
    let mut query = Workspace::of_member(&owner(token).await?);
    if let Some(id) = token.workspace_id {
        query = query.filter(Workspace::id.eq(id));
    }
    match slug {
        Some(slug) => query = query.filter(Workspace::slug.eq(slug)),
        None if token.workspace_id.is_none() => {
            return Err(Failure(
                "Name a workspace: list_workspaces shows the ones you can reach.".into(),
            ));
        }
        None => {}
    }

    query
        .first()
        .await?
        .ok_or_else(|| Failure("That workspace doesn't exist or this token can't reach it.".into()))
}

/// A workspace the token may change templates in: it can write, and its owner may edit marketing there.
async fn editable(token: &PersonalAccessToken, slug: Option<&str>) -> Result<Workspace, Failure> {
    if !token.can(Ability::TemplatesWrite) {
        return Err(Failure("This token can only read templates.".into()));
    }
    let workspace = workspace(token, slug).await?;
    if !owner(token).await?.can(MarketingPolicy::edit, &workspace).await? {
        return Err(Failure("Your role in this workspace can't change templates.".into()));
    }

    Ok(workspace)
}

async fn find(workspace: &Workspace, slug: &str) -> Result<Template, Failure> {
    workspace
        .templates()
        .filter(Template::slug.eq(slug))
        .first()
        .await?
        .ok_or_else(|| {
            Failure(format!(
                "There's no template \"{slug}\". list_templates shows the slugs."
            ))
        })
}

fn saved(workspace: &Workspace, template: &Template, version: &TemplateVersion) -> Reply {
    Ok(CallToolResult::structured(json!({
        "template": template.slug,
        "version": version.number,
        "lint": version.lint.0,
        "preview_url": route!(handlers::templates::show, workspace, template)?,
    })))
}

impl From<Content> for Draft {
    fn from(content: Content) -> Self {
        Draft {
            subject: content.subject,
            html: content.html,
            text: content.text.filter(|text| !text.trim().is_empty()),
            note: content.note,
        }
    }
}

/// Standard or URL-safe alphabet, padding optional.
fn decode_base64(text: &str) -> Option<Vec<u8>> {
    let mut bytes = Vec::with_capacity(text.len() / 4 * 3);
    let (mut buffer, mut bits) = (0u32, 0);
    for c in text.bytes().filter(|c| !c.is_ascii_whitespace()) {
        let value = match c {
            b'A'..=b'Z' => c - b'A',
            b'a'..=b'z' => c - b'a' + 26,
            b'0'..=b'9' => c - b'0' + 52,
            b'+' | b'-' => 62,
            b'/' | b'_' => 63,
            b'=' => break,
            _ => return None,
        };
        buffer = (buffer << 6 | u32::from(value)) & 0xffff;
        bits += 6;
        if bits >= 8 {
            bits -= 8;
            bytes.push((buffer >> bits) as u8);
        }
    }

    Some(bytes)
}

/// Judged by the file's first bytes, not its name.
fn image_type(bytes: &[u8]) -> Option<&'static str> {
    match bytes {
        [0x89, b'P', b'N', b'G', ..] => Some("image/png"),
        [0xff, 0xd8, 0xff, ..] => Some("image/jpeg"),
        [b'G', b'I', b'F', b'8', ..] => Some("image/gif"),
        [b'R', b'I', b'F', b'F', _, _, _, _, b'W', b'E', b'B', b'P', ..] => Some("image/webp"),
        _ => None,
    }
}

async fn versions(template: &Template) -> laravel::Result<(Option<TemplateVersion>, Option<TemplateVersion>)> {
    let draft = templates::current_draft(template).await?;
    let approved = match template.approved_version_id {
        Some(id) => TemplateVersion::find(id).await?,
        None => None,
    };

    Ok((draft, approved))
}
