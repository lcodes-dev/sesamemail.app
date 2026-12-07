pub mod impersonation;
pub mod pause;
pub mod quotas;
pub mod suspension;

use laravel::inertia::{self, Page, props};
use laravel::prelude::*;
use laravel::validation::invalid;
use serde_json::{Value, json};

use crate::actions::tenants::{self, NewTenant};
use crate::billing;
use crate::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, Membership, OPERATOR_STATEMENT, OPERATOR_STATEMENT_VERSION,
    PlatformPolicy, RegionStatus, User, Workspace,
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

/// Every tenant, or when none can exist yet, the account that could serve them and what serving it takes on.
pub async fn index(Authenticated(user): Authenticated<User>) -> laravel::Result<Page> {
    let serving = AwsConnection::serving().await?;
    let is_serving = serving.is_some();
    let account = match serving {
        Some(connection) => Some(connection),
        None => AwsConnection::first_where(AwsConnection::status.eq(ConnectionStatus::Ready)).await?,
    };
    let regions = match &account {
        Some(connection) => connection.sorted_regions().await?,
        None => Vec::new(),
    };

    Ok(inertia::render(
        "admin/tenants/Index",
        props! {
            tenants => Workspace::tenant_traffic().await?,
            serving => is_serving,
            billing => billing::enabled(),
            account => account.map(|connection| json!({
                "id": connection.id,
                "account_id": connection.account_id,
                "regions": regions.iter().map(|region| &region.region).collect::<Vec<_>>(),
            })),
            production_regions => regions.iter()
                .filter(|region| region.status == RegionStatus::Production)
                .map(|region| &region.region)
                .collect::<Vec<_>>(),
            statement => OPERATOR_STATEMENT,
            statement_version => OPERATOR_STATEMENT_VERSION,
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
