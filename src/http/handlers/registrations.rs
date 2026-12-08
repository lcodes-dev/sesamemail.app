use laravel::auth::{Auth, EmailVerification};
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::model::create;
use laravel::prelude::*;

use crate::http::handlers::email_verifications;
use crate::models::{ActorType, Audit, User};

#[laravel::input]
#[validate(anyone)]
pub struct SignUp {
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email, max_length(255), unique(User::email))]
    email: String,
    #[validate(required, password(min = 12))]
    password: Password,
}

pub async fn create() -> Page {
    inertia::render("auth/Register", props! {})
}

pub async fn store(
    auth: Auth<User>,
    verification: EmailVerification<User>,
    Valid(form): Valid<SignUp>,
) -> laravel::Result<Redirect> {
    let user = create!(User {
        name: &form.name,
        email: &form.email,
        password: &form.password,
    })
    .await?;

    Audit::new((ActorType::User, Some(user.id)), "user.signed_up")
        .record()
        .await?;
    auth.login(&user).await?;
    email_verifications::send(&verification, &user).await?;

    Ok(redirect!(email_verifications::create))
}
