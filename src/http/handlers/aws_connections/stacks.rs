use laravel::container::Inject;
use laravel::db;
use laravel::prelude::*;

use super::{SaveConnection, external_id, external_id_key, save};
use crate::http::handlers::aws_connections;
use crate::models::{AwsConnection, AwsConnectionPolicy, CredentialMode, User, Workspace};
use crate::onboarding::Onboarding;
use crate::services::aws::AwsIdentity;

/// The customer opened the console link: the connection waits for their stack to report its role.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    session: Session,
    identity: Inject<dyn AwsIdentity>,
) -> laravel::Result<Redirect> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;
    if Onboarding::of_server(&*identity).await?.is_none() {
        laravel::abort!(404);
    }

    let existing = AwsConnection::of_workspace(&workspace).await?;
    let form = SaveConnection {
        method: CredentialMode::AssumeRole,
        role_arn: None,
        access_key_id: None,
        secret_access_key: None,
    };
    let external_id = external_id(&session, &workspace, existing.as_ref());
    db::transaction(async |_| save(&workspace, &form, external_id).await).await?;
    session.forget(&external_id_key(&workspace));

    Ok(redirect!(aws_connections::create, &workspace))
}
