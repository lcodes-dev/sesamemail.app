use laravel::db;
use laravel::model::create;

use crate::actions::invitations;
use crate::models::{
    ActorType, Audit, AwsConnection, ConnectionRegion, PolicyParameter, Role, SendingStatus, User, Workspace,
    WorkspaceMode, WorkspaceRegion, WorkspaceRegionStatus,
};
use crate::workflows::ProvisionWorkspaceRegion;

pub struct NewTenant<'a> {
    pub name: &'a str,
    pub region: &'a ConnectionRegion,
    pub owner_email: &'a str,
}

/// A tenant starts in the sandbox with the starting quota; its owner gets an invitation.
pub async fn create(admin: &User, connection: &AwsConnection, tenant: NewTenant<'_>) -> laravel::Result<Workspace> {
    let starting_quota: i32 = PolicyParameter::current("tenant.starting_quota").await?;

    db::transaction(async |_| {
        let workspace = create!(Workspace {
            slug: Workspace::unique_slug(tenant.name).await?,
            name: tenant.name,
            mode: WorkspaceMode::Tenant,
            sending_status: SendingStatus::Sandbox,
            home_region: &tenant.region.region,
        })
        .await?;
        let region = create!(WorkspaceRegion {
            workspace_id: workspace.id,
            connection_region_id: tenant.region.id,
            region: &tenant.region.region,
            status: WorkspaceRegionStatus::Provisioning,
            daily_quota: Some(starting_quota),
        })
        .await?;

        Audit {
            workspace_id: Some(workspace.id),
            target: Some(("workspace", workspace.id.to_string())),
            summary: serde_json::json!({ "name": tenant.name, "region": tenant.region.region, "owner": tenant.owner_email }),
            ..Audit::new((ActorType::PlatformAdmin, Some(admin.id)), "tenant.created")
        }
        .record()
        .await?;

        let provision = ProvisionWorkspaceRegion {
            workspace_region_id: region.id,
            credential_version: connection.credential_version,
        };
        let key = provision.unique_key();
        provision.start().unique(key).await?;
        invitations::send(&workspace, tenant.owner_email, Role::Owner, admin).await?;

        Ok(workspace)
    })
    .await
}
