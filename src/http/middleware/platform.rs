use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::models::User;

/// Hides `/admin` from everyone without a platform role.
#[middleware]
pub async fn require_platform_role(
    Authenticated(user): Authenticated<User>,
    request: Request,
    next: Next,
) -> laravel::Result<Response> {
    if user.platform_role.is_none() {
        laravel::abort!(404);
    }

    Ok(next.run(request).await)
}
