use laravel::prelude::*;
use laravel::str::Uuid;

use crate::http::handlers::admin::{overview, tenants};
use crate::models::{ActorType, Audit, Impersonation, User, Workspace};

pub async fn destroy(Authenticated(user): Authenticated<User>, request: Request) -> laravel::Result<Redirect> {
    let Some(workspace_id) = request.session()?.pull::<Uuid>(Impersonation::SESSION_KEY) else {
        return Ok(redirect!(overview::show));
    };

    Audit {
        workspace_id: Some(workspace_id),
        ip: Some(request.ip()),
        ..Audit::new((ActorType::PlatformAdmin, Some(user.id)), "impersonation.ended")
    }
    .record()
    .await?;

    Ok(match Workspace::find(workspace_id).await? {
        Some(workspace) => redirect!(tenants::show, &workspace),
        None => redirect!(overview::show),
    })
}
