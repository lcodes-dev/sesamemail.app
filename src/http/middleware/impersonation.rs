use laravel::http::{Next, middleware};
use laravel::prelude::*;
use laravel::str::Uuid;

use crate::models::{Impersonation, User};

/// Carries an admin's "Open as tenant" from the session into every role check the request makes.
#[middleware]
pub async fn open_impersonation(request: Request, next: Next) -> laravel::Result<Response> {
    let workspace_id = request
        .session()
        .ok()
        .and_then(|session| session.get::<Uuid>(Impersonation::SESSION_KEY));

    if let Some(workspace_id) = workspace_id
        && let Some(user) = request.user::<User>().await?
        && let Some(impersonation) = Impersonation::new(workspace_id, &user)
    {
        impersonation.begin();
    }

    Ok(next.run(request).await)
}
