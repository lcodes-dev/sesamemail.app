use laravel::db;
use laravel::inertia;
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::Uuid;
use laravel::validation::{ValidRequest, invalid};

use crate::http::handlers::admin::platform_connection;
use crate::models::{
    ActorType, Audit, AwsConnection, ConnectionStatus, OPERATOR_STATEMENT_VERSION, OperatorAcceptance, PlatformPolicy,
    User,
};

#[laravel::input]
#[validate(authorize(PlatformPolicy::operate))]
pub struct Acceptance {
    #[validate(required)]
    aws_connection_id: Uuid,
    #[validate(accepted.message("Accept the operator responsibilities to serve tenants."))]
    accepted: bool,
}

/// Accepting the operator statement is what turns an account into the one tenant workspaces send through.
pub async fn store(
    Authenticated(user): Authenticated<User>,
    form: ValidRequest<Acceptance>,
) -> laravel::Result<Redirect> {
    let ip = form.request().ip();
    let Some(mut connection) = AwsConnection::find(form.aws_connection_id).await? else {
        invalid!(aws_connection_id => "That AWS connection no longer exists.");
    };
    if connection.status != ConnectionStatus::Ready {
        invalid!(aws_connection_id => "Finish connecting this AWS account first.");
    }
    if AwsConnection::serving()
        .await?
        .is_some_and(|serving| serving.id != connection.id)
    {
        invalid!(aws_connection_id => "Another AWS account already serves tenants.");
    }

    db::transaction(async |_| {
        create!(OperatorAcceptance {
            user_id: user.id,
            aws_connection_id: connection.id,
            statement_version: OPERATOR_STATEMENT_VERSION,
            ip: Some(ip),
            accepted_at: laravel::now(),
        })
        .await?;
        update!(connection { serves_tenants: true }).await?;

        Audit {
            target: Some(("aws_connection", connection.id.to_string())),
            ip: Some(ip),
            summary: serde_json::json!({
                "account_id": connection.account_id,
                "statement_version": OPERATOR_STATEMENT_VERSION,
            }),
            ..Audit::new((ActorType::PlatformAdmin, Some(user.id)), "tenants.serving_enabled")
        }
        .record()
        .await
        .map(drop)
    })
    .await?;

    inertia::flash("toast", "This AWS account now serves tenant workspaces.")?;

    Ok(redirect!(platform_connection::show))
}
