use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::dashboard;
use crate::models::{ActorType, Audit, AwsConnectionPolicy, SendingStatus, User, Workspace};

/// Lets a workspace the guardrail paused send again, once its owners have dealt with what it found.
pub async fn destroy(Authenticated(user): Authenticated<User>, mut workspace: Workspace) -> laravel::Result<Redirect> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    update!(workspace {
        sending_status: SendingStatus::Active,
        status_note: None::<String>,
    })
    .await?;
    Audit {
        workspace_id: Some(workspace.id),
        ..Audit::new((ActorType::User, Some(user.id)), "workspace.resumed")
    }
    .record()
    .await?;
    inertia::flash("toast", "Sending resumed.")?;

    Ok(redirect!(dashboard::show, &workspace))
}
