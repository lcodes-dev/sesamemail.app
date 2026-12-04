use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use serde_json::{Value, json};

use crate::models::{
    AwsConnection, ConnectionStatus, OPERATOR_STATEMENT, OPERATOR_STATEMENT_VERSION, OperatorAcceptance,
    PlatformPolicy, User,
};

/// Which AWS account serves tenant workspaces, and the operator statement an owner accepts to turn that on.
pub async fn show(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let connections = AwsConnection::query()
        .filter(AwsConnection::status.eq(ConnectionStatus::Ready))
        .with(AwsConnection::workspace)
        .get()
        .await?;
    let mut rows = Vec::new();
    for connection in &connections {
        rows.push(row(connection).await?);
    }

    Ok(inertia::render(
        "admin/PlatformConnection",
        props! {
            connections => rows,
            statement => OPERATOR_STATEMENT,
            statement_version => OPERATOR_STATEMENT_VERSION,
            can_operate => user.can(PlatformPolicy::operate, ()).await?,
        },
    ))
}

async fn row(connection: &AwsConnection) -> laravel::Result<Value> {
    let acceptance = OperatorAcceptance::query()
        .filter(OperatorAcceptance::aws_connection_id.eq(connection.id))
        .with(OperatorAcceptance::user)
        .order_by(OperatorAcceptance::accepted_at.desc())
        .first()
        .await?;
    let regions: Vec<String> = connection
        .sorted_regions()
        .await?
        .into_iter()
        .map(|region| region.region)
        .collect();

    Ok(json!({
        "id": connection.id,
        "workspace": connection.workspace.try_loaded().and_then(Option::as_ref).map(|workspace| workspace.name.clone()),
        "account_id": connection.account_id,
        "serves_tenants": connection.serves_tenants,
        "regions": regions,
        "accepted": acceptance.map(|acceptance| json!({
            "by": acceptance.user.name.clone(),
            "at": acceptance.accepted_at,
            "version": acceptance.statement_version,
        })),
    }))
}
