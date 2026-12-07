use laravel::container::Inject;
use laravel::db;
use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::time::SignedDuration;
use serde::Serialize;
use serde_json::{Value, json};

use crate::ingest;
use crate::models::{
    AwsConnection, ConnectionStatus, OPERATOR_STATEMENT, OPERATOR_STATEMENT_VERSION, OperatorAcceptance,
    PlatformPolicy, User,
};
use crate::services::aws::EventQueue;

#[derive(Serialize, db::FromRow)]
struct DroppedEvents {
    reason: String,
    count: i64,
}

/// Which AWS account serves tenant workspaces, and how SES events flow back from every connected region.
pub async fn show(Authenticated(user): Authenticated<User>, queue: Inject<dyn EventQueue>) -> laravel::Result<Page> {
    let connections = AwsConnection::query()
        .filter(AwsConnection::status.eq(ConnectionStatus::Ready))
        .with(AwsConnection::workspace)
        .get()
        .await?;
    let mut rows = Vec::new();
    for connection in &connections {
        rows.push(row(connection).await?);
    }

    let since = laravel::time::today() - SignedDuration::from_hours(7 * 24);
    let drops =
        db::query!("SELECT reason, SUM(count)::bigint AS count FROM ingest_drops WHERE day >= {since} GROUP BY reason")
            .select_as::<DroppedEvents>()
            .await?;

    Ok(inertia::render(
        "admin/Settings",
        props! {
            connections => rows,
            regions => ingest::health(&*queue).await?,
            drops,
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
