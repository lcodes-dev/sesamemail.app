use laravel::inertia;
use laravel::model::create;
use laravel::prelude::*;

use crate::http::handlers::identities;
use crate::models::{Identity, IdentityKind, IdentityPolicy, Sender, User, Workspace};

#[laravel::input]
#[validate(authorize(IdentityPolicy::manage, route("workspace")))]
pub struct AddSender {
    #[transform(lowercase)]
    #[validate(
        required,
        max_length(64),
        regex(r"\A[a-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*\z"),
        unique(Sender::local_part, filter = Sender::identity_id.eq(route::<Identity>("identity"))),
        label = "address"
    )]
    local_part: String,
    #[validate(email, max_length(254), label = "reply-to")]
    reply_to: Option<String>,
}

pub async fn store(
    workspace: Workspace,
    identity: Identity,
    Valid(form): Valid<AddSender>,
) -> laravel::Result<Redirect> {
    if identity.kind != IdentityKind::Domain {
        return Err(laravel::abort(404));
    }

    create!(Sender {
        workspace_id: workspace.id,
        identity_id: identity.id,
        local_part: form.local_part,
        reply_to: form.reply_to,
    })
    .await?;

    Ok(redirect!(identities::show, &workspace, &identity))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
    sender: Sender,
) -> laravel::Result<Redirect> {
    user.authorize(IdentityPolicy::manage, &workspace).await?;

    inertia::flash("toast", format!("{}@{} was removed.", sender.local_part, identity.name))?;
    sender.delete().await?;

    Ok(redirect!(identities::show, &workspace, &identity))
}
