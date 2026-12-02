use std::net::IpAddr;

use laravel::auth::Auth;
use laravel::hash::Password;
use laravel::rate_limit::{self, Limit};

use crate::models::User;

pub async fn attempt(
    auth: &Auth<User>,
    email: &str,
    password: &Password,
    ip: IpAddr,
    remember: bool,
) -> laravel::Result<User> {
    let limit = Limit::per_minute(5);
    let key = format!("login:{}|{ip}", email.to_lowercase());

    rate_limit::check(&key, limit).await??;

    match auth.attempt(email, password).remember(remember).await {
        Ok(user) => {
            rate_limit::clear(&key).await?;
            Ok(user)
        }
        Err(error) => {
            rate_limit::hit(&key, limit).await?;
            Err(error)
        }
    }
}
