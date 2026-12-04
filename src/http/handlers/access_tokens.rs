use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;

use crate::models::{Ability, ActorType, Audit, MarketingPolicy, PersonalAccessToken, User, Workspace};

#[laravel::input]
#[validate(anyone)]
pub struct CreateAccessToken {
    #[validate(required, max_length(80))]
    name: String,
    this_workspace_only: bool,
    can_edit: bool,
}

pub async fn index(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let tokens = user
        .personal_access_tokens()
        .filter(PersonalAccessToken::revoked_at.is_null() & PersonalAccessToken::oauth_client_id.is_null())
        .order_by(PersonalAccessToken::created_at.desc())
        .get()
        .await?;

    Ok(inertia::render(
        "access_tokens/Index",
        props! {
            tokens,
            mcp_url => format!("{}/mcp", laravel::config().app.url.trim_end_matches('/')),
            can_edit => user.can(MarketingPolicy::edit, &workspace).await?,
        },
    ))
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    Valid(form): Valid<CreateAccessToken>,
) -> laravel::Result<Redirect> {
    let mut abilities = vec![Ability::TemplatesRead];
    if form.can_edit {
        user.authorize(MarketingPolicy::edit, &workspace).await?;
        abilities.push(Ability::TemplatesWrite);
    }
    let restriction = form.this_workspace_only.then_some(&workspace);
    let (token, plaintext) = PersonalAccessToken::issue(&user, &form.name, restriction, abilities).await?;

    audit(&user, &token, "access_token.created").await?;
    inertia::flash("access_token", plaintext)?;

    Ok(redirect!(index, &workspace))
}

pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut access_token: PersonalAccessToken,
) -> laravel::Result<Redirect> {
    if access_token.user_id != user.id {
        return Err(laravel::abort(404));
    }

    update!(access_token {
        revoked_at: Some(laravel::now())
    })
    .await?;
    audit(&user, &access_token, "access_token.revoked").await?;
    inertia::flash("toast", format!("{} was revoked.", access_token.name))?;

    Ok(redirect!(index, &workspace))
}

async fn audit(user: &User, token: &PersonalAccessToken, action: &'static str) -> laravel::Result<()> {
    Audit {
        workspace_id: token.workspace_id,
        target: Some(("personal_access_token", token.id.to_string())),
        summary: serde_json::json!({ "name": token.name, "abilities": token.abilities.0 }),
        ..Audit::new((ActorType::User, Some(user.id)), action)
    }
    .record()
    .await
    .map(drop)
}
