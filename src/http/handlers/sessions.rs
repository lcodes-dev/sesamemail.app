use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::inertia::{self, Inertia, props};
use laravel::prelude::*;
use laravel::validation::ValidRequest;

use crate::actions::login;
use crate::http::handlers::{home, setup};
use crate::models::User;

#[laravel::input]
#[validate(anyone)]
pub struct Login {
    #[transform(lowercase)]
    #[validate(required, email)]
    email: String,
    #[validate(required)]
    password: Password,
    #[serde(default)]
    remember: bool,
}

#[laravel::auth::page(login)]
pub async fn create() -> laravel::Result<Response> {
    if !User::query().exists().await? {
        return Ok(redirect!(setup::create).into_response());
    }

    Ok(inertia::render("auth/Login", props! {}).into_response())
}

pub async fn store(auth: Auth<User>, login: ValidRequest<Login>) -> laravel::Result<Redirect> {
    let ip = login.request().ip();
    login::attempt(&auth, &login.email, &login.password, ip, login.remember).await?;

    Ok(Redirect::intended(home::show, ()))
}

pub async fn destroy(auth: Auth<User>, inertia: Inertia) -> laravel::Result<Redirect> {
    auth.logout().await?;

    inertia.clear_history();

    Ok(redirect!(create))
}
