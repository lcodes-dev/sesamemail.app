use laravel::auth::{Auth, RememberToken};
use laravel::db::{self, col};
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::model::update;
use laravel::prelude::*;
use laravel::url;
use sha2::{Digest, Sha256};

use crate::http::handlers::home;
use crate::models::User;

#[laravel::input]
#[validate(anyone)]
pub struct NewPassword {
    #[validate(required, password, confirmed)]
    password: Password,
}

#[laravel::query]
pub struct Fingerprint {
    #[default]
    v: String,
}

/// A one-hour reset link for `user:reset-link`, for installs without working mail.
///
/// The link carries a fingerprint of the current password hash, so it stops working once used.
pub fn link(user: &User) -> laravel::Result<String> {
    url::temporary_signed_route(
        edit,
        60.minutes(),
        [("user", user.id.to_string()), ("v", fingerprint(user))],
    )
}

pub async fn edit(user: User, Query(query): Query<Fingerprint>, request: Request) -> laravel::Result<Page> {
    Ok(inertia::render(
        "auth/ResetPassword",
        props! {
            action => request.uri().to_string(),
            email => user.email.clone(),
            expired => query.v != fingerprint(&user),
        },
    ))
}

pub async fn update(
    mut user: User,
    Query(query): Query<Fingerprint>,
    auth: Auth<User>,
    Valid(form): Valid<NewPassword>,
) -> laravel::Result<Redirect> {
    if query.v != fingerprint(&user) {
        laravel::abort!(403);
    }

    update!(user {
        password: &form.password,
        remember_token: None::<RememberToken>
    })
    .await?;
    db::table("sessions")
        .filter(col("user_id").eq(user.id))
        .delete()
        .await?;

    auth.login(&user).await?;

    Ok(redirect!(home::show))
}

fn fingerprint(user: &User) -> String {
    hex::encode(&Sha256::digest(user.password.as_str().as_bytes())[..8])
}
