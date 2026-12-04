pub mod impersonation;
pub mod pause;
pub mod quotas;
pub mod suspension;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::actions::tenants::{self, NewTenant};
use crate::models::{
    AwsConnection, ConnectionRegion, Membership, PlatformPolicy, RegionStatus, User, Workspace, WorkspaceMode,
    WorkspaceRegion,
};

#[laravel::input]
#[validate(authorize(PlatformPolicy::operate))]
pub struct Tenant {
    #[validate(required, max_length(80))]
    name: String,
    #[validate(required)]
    region: String,
    #[validate(required, email, max_length(255), label = "owner email")]
    owner_email: String,
}

pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let workspaces = Workspace::query()
        .filter(Workspace::mode.eq(WorkspaceMode::Tenant))
        .order_by(Workspace::name.asc())
        .get()
        .await?;
    let mut tenants = Vec::new();
    for workspace in workspaces {
        tenants.push(row(workspace).await?);
    }
    let connection = AwsConnection::serving().await?;
    let regions = match &connection {
        Some(connection) => production_regions(connection).await?,
        None => Vec::new(),
    };

    Ok(inertia::render(
        "admin/tenants/Index",
        props! {
            tenants,
            serving => connection.is_some(),
            regions => regions.into_iter().map(|region| region.region).collect::<Vec<_>>(),
            can_operate => user.can(PlatformPolicy::operate, ()).await?,
        },
    ))
}

pub async fn store(Authenticated(user): Authenticated<User>, Valid(form): Valid<Tenant>) -> laravel::Result<Redirect> {
    let Some(connection) = AwsConnection::serving().await? else {
        invalid!(region => "Turn on tenant serving for an AWS account first.");
    };
    let Some(region) = production_regions(&connection)
        .await?
        .into_iter()
        .find(|region| region.region == form.region)
    else {
        invalid!(region => format!("{} can't take tenants yet.", form.region));
    };

    let workspace = tenants::create(
        &user,
        &connection,
        NewTenant {
            name: &form.name,
            region: &region,
            owner_email: &form.owner_email,
        },
    )
    .await?;

    inertia::flash(
        "toast",
        format!("{} was created and its owner invited.", workspace.name),
    )?;

    Ok(redirect!(index))
}

pub async fn show(Authenticated(user): Authenticated<User>, workspace: Workspace) -> laravel::Result<Page> {
    let mut regions = Vec::new();
    for region in workspace.regions().get().await? {
        let connection_region = region.connection_region().first_or_fail().await?;
        regions.push(json!({
            "region": region.region,
            "status": region.status,
            "provision_error": region.provision_error,
            "ses_tenant_name": region.ses_tenant_name,
            "ses_tenant_aws_status": region.ses_tenant_aws_status,
            "daily_quota": region.daily_quota,
            "sent_24h": region.sent_24h().await?,
            "max_24h": connection_region.max_24h,
        }));
    }
    let members: Vec<Value> = workspace
        .memberships()
        .with(Membership::user)
        .get()
        .await?
        .into_iter()
        .map(|membership| {
            json!({
                "name": membership.user.name.clone(),
                "email": membership.user.email.clone(),
                "role": membership.role,
                "status": membership.status,
            })
        })
        .collect();

    Ok(inertia::render(
        "admin/tenants/Show",
        props! {
            tenant => json!({
                "slug": workspace.slug,
                "name": workspace.name,
                "mode": workspace.mode,
                "sending_status": workspace.sending_status,
                "status_note": workspace.status_note,
                "created_at": workspace.created_at,
            }),
            regions,
            members,
            can_operate => user.can(PlatformPolicy::operate, ()).await?,
        },
    ))
}

async fn production_regions(connection: &AwsConnection) -> laravel::Result<Vec<ConnectionRegion>> {
    Ok(connection
        .sorted_regions()
        .await?
        .into_iter()
        .filter(|region| region.status == RegionStatus::Production)
        .collect())
}

async fn row(workspace: Workspace) -> laravel::Result<Value> {
    let region = workspace
        .regions()
        .filter(WorkspaceRegion::region.eq(&workspace.home_region))
        .first()
        .await?;

    Ok(json!({
        "slug": workspace.slug,
        "name": workspace.name,
        "sending_status": workspace.sending_status,
        "status_note": workspace.status_note,
        "home_region": workspace.home_region,
        "region_status": region.as_ref().map(|region| region.status),
        "daily_quota": region.and_then(|region| region.daily_quota),
        "created_at": workspace.created_at,
    }))
}
