use laravel::container::Inject;
use laravel::db;
use laravel::model::update;
use laravel::prelude::*;
use laravel::validation::invalid;

use super::{SaveConnection, external_id, external_id_key, save};
use crate::http::handlers::aws_connections;
use crate::models::{
    AwsConnection, AwsConnectionPolicy, ConnectionStatus, CredentialMode, User, Workspace, external_id_digest,
    new_external_id,
};
use crate::onboarding::Onboarding;
use crate::services::aws::AwsIdentity;

#[laravel::input]
#[validate(authorize(AwsConnectionPolicy::manage, route("workspace")))]
pub struct LaunchStack {
    #[validate(required)]
    region: String,
}

/// The customer opened the console link: the connection waits for their stack to report its role. The stack's
/// region becomes the workspace's home region, so it's the first one Sesame sends from.
pub async fn store(
    mut workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
    Valid(form): Valid<LaunchStack>,
) -> laravel::Result<Redirect> {
    let Some(onboarding) = Onboarding::of_server(&*identity).await? else {
        laravel::abort!(404);
    };
    if !onboarding.regions.contains(&form.region) {
        invalid!(region => format!("Sesame doesn't send from {}.", form.region));
    }

    let existing = AwsConnection::of_workspace(&workspace).await?;
    let connection = SaveConnection {
        method: CredentialMode::AssumeRole,
        role_arn: None,
        access_key_id: None,
        secret_access_key: None,
    };
    let external_id = external_id(&session, &workspace, existing.as_ref());
    db::transaction(async |_| {
        update!(workspace {
            home_region: form.region.clone()
        })
        .await?;
        save(&workspace, &connection, external_id).await
    })
    .await?;
    session.forget(&external_id_key(&workspace));

    Ok(redirect!(aws_connections::create, &workspace))
}

/// Start over after a stack failed: the page goes back to picking a region, and a new external ID makes a new
/// link with a new stack name, turning away whatever the old stack might still report. A connection that never
/// reached an account is simply dropped; one that did keeps its regions and identities.
pub async fn destroy(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
) -> laravel::Result<Redirect> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    session.forget(&external_id_key(&workspace));
    let Some(mut connection) = AwsConnection::of_workspace(&workspace).await? else {
        return Ok(redirect!(aws_connections::create, &workspace));
    };
    if !connection.awaiting_stack() {
        return Ok(redirect!(aws_connections::create, &workspace));
    }

    if connection.account_id.is_none() {
        connection.delete().await?;
    } else {
        let external_id = new_external_id();
        update!(connection {
            external_id_digest: Some(external_id_digest(&external_id)),
            external_id: Some(external_id),
            status: ConnectionStatus::Failed,
            last_error: Some("You started over. Open the AWS console to create the stack again.".to_owned()),
        })
        .await?;
    }

    Ok(redirect!(aws_connections::create, &workspace))
}
