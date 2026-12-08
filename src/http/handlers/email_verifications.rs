use laravel::auth::{EmailVerification, InvalidVerificationLink, MustVerifyEmail};
use laravel::inertia::{self, props};
use laravel::mail;
use laravel::prelude::*;
use laravel::url::InvalidSignature;

use crate::http::handlers::home;
use crate::mail::VerifyEmail;
use crate::models::User;

#[laravel::auth::page(verification_notice)]
pub async fn create(Authenticated(user): Authenticated<User>) -> Response {
    if user.has_verified_email() {
        return Redirect::intended(home::show, ()).into_response();
    }

    inertia::render("auth/VerifyEmail", props! { email => &user.email }).into_response()
}

pub async fn store(
    Authenticated(user): Authenticated<User>,
    verification: EmailVerification<User>,
) -> laravel::Result<Redirect> {
    if user.has_verified_email() {
        return Ok(Redirect::intended(home::show, ()));
    }

    send(&verification, &user).await?;
    inertia::flash("toast", "We've sent you a new link.")?;

    Ok(Redirect::back())
}

#[laravel::auth::page(verify_email)]
pub async fn show(verification: EmailVerification<User>) -> laravel::Result<Redirect> {
    if let Err(error) = verification.verify().await {
        if error.is::<InvalidSignature>() || error.is::<InvalidVerificationLink>() {
            inertia::flash("toast", "That link has expired. We can send you a new one.")?;
            return Ok(redirect!(create));
        }
        return Err(error);
    }

    Ok(Redirect::intended(home::show, ()))
}

pub async fn send(verification: &EmailVerification<User>, user: &User) -> laravel::Result<()> {
    let url = verification.url(user)?;

    mail::to(user)
        .queue(VerifyEmail {
            name: user.name.clone(),
            url,
        })
        .await
}
