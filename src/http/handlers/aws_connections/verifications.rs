use laravel::inertia;
use laravel::model::update;
use laravel::prelude::*;

use crate::http::handlers::aws_connections;
use crate::models::{ActorType, Audit, AwsConnection, AwsConnectionPolicy, ConnectionStatus, User, Workspace};

pub async fn store(
    Authenticated(user): Authenticated<User>,
    workspace: Workspace,
    mut connection: AwsConnection,
) -> laravel::Result<Redirect> {
    user.authorize(AwsConnectionPolicy::manage, &workspace).await?;

    if connection.status != ConnectionStatus::Pending {
        let regions = connection
            .sorted_regions()
            .await?
            .into_iter()
            .map(|region| region.region)
            .collect();
        update!(connection {
            status: ConnectionStatus::Pending,
            last_error: None::<String>,
        })
        .await?;

        Audit {
            workspace_id: Some(workspace.id),
            target: Some(("aws_connection", connection.id.to_string())),
            ..Audit::new((ActorType::User, Some(user.id)), "aws_connection.retested")
        }
        .record()
        .await?;

        aws_connections::connect(&workspace, &connection, regions, false).await?;
        inertia::flash("toast", "Testing the connection again…")?;
    }

    Ok(redirect!(aws_connections::show, &workspace, &connection))
}
