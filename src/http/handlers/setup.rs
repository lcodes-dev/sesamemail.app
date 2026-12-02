use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;

use crate::actions::setup::{self, FirstAdmin};
use crate::http::handlers::home;
use crate::models::User;

#[laravel::input]
#[validate(anyone)]
pub struct CompleteSetup {
    #[validate(required, max_length(255))]
    name: String,
    #[transform(lowercase)]
    #[validate(required, email, max_length(255))]
    email: String,
    #[validate(required, password, confirmed)]
    password: Password,
    #[validate(max_length(80))]
    workspace: Option<String>,
}

pub async fn create() -> Page {
    inertia::render("Setup", props! {})
}

pub async fn store(auth: Auth<User>, Valid(form): Valid<CompleteSetup>) -> laravel::Result<Redirect> {
    let admin = FirstAdmin {
        name: form.name,
        email: form.email,
        password: form.password,
        workspace: form.workspace.filter(|name| !name.trim().is_empty()),
    };

    let Some(user) = setup::complete(admin).await? else {
        laravel::abort!(404);
    };

    auth.login(&user).await?;

    Ok(redirect!(home::show))
}
