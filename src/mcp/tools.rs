use laravel::axum::http::request::Parts;
use laravel::context::Context;
use rmcp::handler::server::tool::{Extension, IntoCallToolResult, ToolCallContext};
use rmcp::handler::server::wrapper::Parameters;
use rmcp::model::{CallToolRequestParams, CallToolResponse, CallToolResult, ContentBlock};
use rmcp::schemars::JsonSchema;
use rmcp::service::RequestContext;
use rmcp::{ErrorData, RoleServer, ServerHandler, tool, tool_handler, tool_router};
use serde::Deserialize;
use serde_json::json;

use crate::actions::templates::{self, BUILT_IN};
use crate::models::{McpCall, PersonalAccessToken, Template, TemplateAsset, TemplateVersion, User, Workspace};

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

async fn versions(template: &Template) -> laravel::Result<(Option<TemplateVersion>, Option<TemplateVersion>)> {
    let draft = templates::current_draft(template).await?;
    let approved = match template.approved_version_id {
        Some(id) => TemplateVersion::find(id).await?,
        None => None,
    };

    Ok((draft, approved))
}
