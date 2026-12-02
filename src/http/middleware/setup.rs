use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::models::User;

/// `/setup` exists only until the first user does.
#[middleware]
pub async fn ensure_setup_pending(request: Request, next: Next) -> laravel::Result<Response> {
    if User::query().exists().await? {
        laravel::abort!(404);
    }

    Ok(next.run(request).await)
}
