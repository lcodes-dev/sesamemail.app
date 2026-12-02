use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::dashboard;
use crate::models::{ActorType, Audit, Membership, MembershipStatus, User};

#[laravel::input]
#[validate(anyone)]
pub struct NewAccount {
    #[validate(required, max_length(255))]
    name: String,
    #[validate(required, password, confirmed)]
    password: Password,
}

#[laravel::input]
#[validate(anyone)]
pub struct ExistingAccount {
    #[validate(required)]
    password: Password,
}

pub async fn show(Params(token): Params<String>) -> laravel::Result<Page> {
    let Some(membership) = Membership::invited_by_token(&token).await? else {
        laravel::abort!(404);
    };

    Ok(inertia::render(
        "Invitation",
        props! {
            token => token,
            workspace => membership.workspace.name.clone(),
            email => membership.user.email.clone(),
            new_account => membership.user.email_verified_at.is_none(),
        },
    ))
}

pub async fn store(Params(token): Params<String>, auth: Auth<User>, request: Request) -> laravel::Result<Redirect> {
    let Some(mut membership) = Membership::invited_by_token(&token).await? else {
        laravel::abort!(404);
    };
    let mut user = membership.user.clone();

    if user.email_verified_at.is_none() {
        let form: NewAccount = request.validate().await?;

        update!(user {
            name: form.name,
            password: &form.password,
            email_verified_at: laravel::now(),
        })
        .await?;
        auth.login(&user).await?;
    } else {
        let form: ExistingAccount = request.validate().await?;

        auth.attempt(&user.email, &form.password).await?;
    }

    update!(membership {
        status: MembershipStatus::Active,
        invite_token_hash: None::<String>,
    })
    .await?;

    Audit {
        workspace_id: Some(membership.workspace_id),
        target: Some(("membership", membership.id.to_string())),
        ip: Some(request.ip()),
        ..Audit::new((ActorType::User, Some(user.id)), "invitation.accepted")
    }
    .record()
    .await?;

    Ok(redirect!(dashboard::show, &*membership.workspace))
}
