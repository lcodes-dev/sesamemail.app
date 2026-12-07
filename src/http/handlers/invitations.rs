use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;

use crate::actions::{invitations, login};
use crate::http::handlers::dashboard;
use crate::models::{INVITATION_LIFETIME, Membership, User};

#[laravel::input]
#[validate(anyone)]
pub struct NewAccount {
    #[validate(required, max_length(255))]
    name: String,
    #[validate(required, password)]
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

    let inviter = match membership.invited_by {
        Some(id) => User::find(id).await?.map(|inviter| inviter.name),
        None => None,
    };

    Ok(inertia::render(
        "Invitation",
        props! {
            token => token,
            workspace => membership.workspace.name.clone(),
            email => membership.user.email.clone(),
            role => membership.role,
            inviter,
            expires_at => membership.invited_at.map(|invited_at| invited_at + INVITATION_LIFETIME),
            new_account => membership.user.email_verified_at.is_none(),
        },
    ))
}

pub async fn store(Params(token): Params<String>, auth: Auth<User>, request: Request) -> laravel::Result<Redirect> {
    let Some(membership) = Membership::invited_by_token(&token).await? else {
        laravel::abort!(404);
    };
    let mut user = membership.user.clone();
    let workspace = membership.workspace.clone();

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

        login::attempt(&auth, &user.email, &form.password, request.ip(), false).await?;
    }

    invitations::accept(membership, request.ip()).await?;

    Ok(redirect!(dashboard::show, &*workspace))
}
