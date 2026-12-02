use laravel::console::{Console, command};

use crate::http::handlers::signed_password_resets;
use crate::models::User;

/// Print a one-hour password reset link, for installs where email doesn't work yet.
#[command("user:reset-link")]
pub async fn user_reset_link(
    /// The email address the user logs in with.
    email: String,
    console: &mut Console,
) -> laravel::Result<u8> {
    let Some(user) = User::first_where(User::email.eq(email.to_lowercase())).await? else {
        console.error(format!("No user logs in as `{email}`."));
        return Ok(1);
    };

    console.line(signed_password_resets::link(&user)?);

    Ok(0)
}
