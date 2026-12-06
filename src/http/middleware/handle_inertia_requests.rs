use laravel::inertia::{self, Props, props};
use laravel::prelude::*;
use serde::Serialize;

use crate::config::saas_enabled;
use crate::models::{
    Identity, IdentityStatus, Impersonation, Membership, Role, User, Webhook, Workspace, WorkspaceMode,
};

pub struct HandleInertiaRequests;

impl inertia::Middleware for HandleInertiaRequests {
    async fn share(&self, request: &Request) -> laravel::Result<Props> {
        let user = request.user::<User>().await?;
        let workspaces = match &user {
            Some(user) => workspaces_of(user).await?,
            None => Vec::new(),
        };
        let workspace = match (&user, request.route("workspace")) {
            (Some(user), Some(_)) => current_workspace(request, user).await?,
            _ => None,
        };

        Ok(props! {
            name => laravel::config().app.name.clone(),
            status => request.session().ok().and_then(|session| session.get::<String>("status")),
            user => user.map(|user| SharedUser {
                id: user.id.to_string(),
                name: user.name,
                email: user.email,
                platform_role: user.platform_role,
            }),
            workspace,
            workspaces,
            saas_enabled => saas_enabled(),
        })
    }

    fn error_page(&self) -> Option<&str> {
        Some("Error")
    }
}

#[derive(Serialize)]
struct SharedUser {
    id: String,
    name: String,
    email: String,
    platform_role: Option<crate::models::PlatformRole>,
}

#[derive(Serialize)]
struct SharedWorkspace {
    slug: String,
    name: String,
    mode: WorkspaceMode,
    home_region: String,
    role: Role,
    unverified_senders: u64,
    failing_webhooks: usize,
    impersonating: bool,
}

#[derive(Serialize)]
struct WorkspaceLink {
    slug: String,
    name: String,
}

async fn current_workspace(request: &Request, user: &User) -> laravel::Result<Option<SharedWorkspace>> {
    let Ok(workspace) = request.model::<Workspace>("workspace").await else {
        return Ok(None);
    };
    let Some(role) = Membership::role_of(workspace.id, user.id).await? else {
        return Ok(None);
    };

    let unverified_senders = workspace
        .identities()
        .filter(Identity::status.ne(IdentityStatus::Verified))
        .count()
        .await?;

    Ok(Some(SharedWorkspace {
        unverified_senders,
        failing_webhooks: Webhook::failing_count(workspace.id).await?,
        impersonating: Impersonation::current().is_some_and(|impersonation| impersonation.workspace_id == workspace.id),
        slug: workspace.slug,
        name: workspace.name,
        mode: workspace.mode,
        home_region: workspace.home_region,
        role,
    }))
}

async fn workspaces_of(user: &User) -> laravel::Result<Vec<WorkspaceLink>> {
    let workspaces = Workspace::of_member(user).get().await?;

    Ok(workspaces
        .into_iter()
        .map(|workspace| WorkspaceLink {
            slug: workspace.slug,
            name: workspace.name,
        })
        .collect())
}
