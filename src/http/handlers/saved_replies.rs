use laravel::inertia::{self, Page, props};
use laravel::model::{create, update};
use laravel::prelude::*;

use crate::models::{InboxPolicy, SavedReply, User, Workspace};

#[laravel::input]
#[validate(authorize(InboxPolicy::work, route("workspace")))]
pub struct SaveReply {
    #[validate(required, max_length(80))]
    name: String,
    #[validate(required, max_length(20_000))]
    body: String,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    user.authorize(InboxPolicy::work, &workspace).await?;

    Ok(inertia::render(
        "saved_replies/Index",
        props! {
            saved_replies => SavedReply::query()
                .filter(SavedReply::workspace_id.eq(workspace.id))
                .order_by(SavedReply::name.asc())
                .get()
                .await?,
        },
    ))
}

pub async fn store(workspace: Workspace, Valid(form): Valid<SaveReply>) -> laravel::Result<Redirect> {
    create!(SavedReply {
        workspace_id: workspace.id,
        name: form.name,
        body: form.body,
    })
    .await?;

    Ok(Redirect::back())
}

pub async fn update(mut saved_reply: SavedReply, Valid(form): Valid<SaveReply>) -> laravel::Result<Redirect> {
    update!(saved_reply {
        name: form.name,
        body: form.body,
    })
    .await?;

    Ok(Redirect::back())
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    saved_reply: SavedReply,
) -> laravel::Result<Redirect> {
    user.authorize(InboxPolicy::work, &workspace).await?;
    saved_reply.delete().await?;

    Ok(Redirect::back())
}
