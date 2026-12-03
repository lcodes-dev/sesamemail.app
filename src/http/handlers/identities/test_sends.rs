use laravel::inertia;
use laravel::prelude::*;

use crate::actions::sending::{self, Origin, Outgoing, SendError};
use crate::http::handlers::identities;
use crate::models::{Identity, IdentityKind, IdentityPolicy, Payload, User, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    identity: Identity,
) -> laravel::Result<Redirect> {
    user.authorize(IdentityPolicy::manage, &workspace).await?;

    let from = match identity.kind {
        IdentityKind::Email => identity.name.clone(),
        IdentityKind::Domain => format!("test@{}", identity.name),
    };
    let outgoing = Outgoing {
        payload: Payload {
            from,
            to: vec![user.email.clone()],
            subject: format!("Test from {} via Sesame", identity.name),
            text: Some(format!(
                "This test was sent from {} in {}.",
                identity.name, identity.region
            )),
            ..Payload::default()
        },
        region: Some(identity.region.clone()),
        client_ref: None,
    };

    let toast = match sending::admit(&workspace, Origin::Test, outgoing, None).await {
        Ok(_) => format!("Test sent to {}.", user.email),
        Err(error) => match error.downcast_ref::<SendError>() {
            Some(refused) => format!("The test wasn't sent: {refused}"),
            None => return Err(error),
        },
    };
    inertia::flash("toast", toast)?;

    Ok(redirect!(identities::show, &workspace, &identity))
}
