use laravel::http::{Next, middleware};
use laravel::prelude::*;

use crate::config::saas_enabled;

/// Self-hosted Sesame keeps first-run setup and invitations; only the SaaS lets people sign up.
#[middleware]
pub async fn require_saas(request: Request, next: Next) -> laravel::Result<Response> {
    if !saas_enabled() {
        laravel::abort!(404);
    }

    Ok(next.run(request).await)
}
