use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::aws_connections::{self, log_subjects};
use crate::models::{
    ActorType, Audit, AwsConnection, AwsConnectionPolicy, ConnectionRegion, ConnectionStatus, ProvisionStep, User,
    Workspace,
};
use crate::workflows::ConnectAws;

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut connection: AwsConnection,
) -> laravel::Result<Redirect> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    let regions = connection
        .regions()
        .order_by(ConnectionRegion::region.asc())
        .pluck(ConnectionRegion::region)
        .await?;
    ProvisionStep::clear(&log_subjects(&workspace, &connection).await?).await?;
    update!(connection {
        status: ConnectionStatus::Pending,
        last_error: None::<String>,
    })
    .await?;

    let mut audit = Audit::new((ActorType::User, Some(user.id)), "aws_connection.retested");
    audit.workspace_id = Some(workspace.id);
    audit.target = Some(("aws_connection", connection.id.to_string()));
    audit.record().await?;

    let connect = ConnectAws {
        connection_id: connection.id,
        credential_version: connection.credential_version,
        regions,
    };
    let key = connect.unique_key();
    connect.start().unique(key).await?;
    inertia::flash("toast", "Testing the connection again…")?;

    Ok(redirect!(aws_connections::show, &workspace, &connection))
}
