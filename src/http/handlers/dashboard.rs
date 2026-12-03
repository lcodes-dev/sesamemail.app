use laravel::inertia::{self, Page, props};
use serde::Serialize;

use crate::models::{
    AwsConnection, ConnectionRegion, Identity, RegionStatus, WiringStatus, Workspace, WorkspaceRegion,
    WorkspaceRegionStatus,
};

#[derive(Serialize)]
struct RegionCard {
    region: String,
    status: WorkspaceRegionStatus,
    access: RegionStatus,
    max_24h: f64,
    max_rate: f64,
    sent_24h: f64,
    error: Option<String>,
}

pub async fn show(workspace: Workspace) -> laravel::Result<Page> {
    let connection = AwsConnection::of_workspace(&workspace).await?;
    let problems = match &connection {
        Some(connection) => wiring_problems(connection).await?,
        None => Vec::new(),
    };
    let regions = workspace
        .regions()
        .with(WorkspaceRegion::connection_region)
        .order_by(WorkspaceRegion::region.asc())
        .get()
        .await?;
    let identities = workspace
        .identities()
        .order_by(Identity::created_at.asc())
        .get()
        .await?;

    Ok(inertia::render(
        "Dashboard",
        props! {
            connection,
            regions => regions.into_iter().filter_map(RegionCard::new).collect::<Vec<_>>(),
            problems,
            identities,
        },
    ))
}

async fn wiring_problems(connection: &AwsConnection) -> laravel::Result<Vec<String>> {
    let failed = connection
        .regions()
        .filter(ConnectionRegion::wiring_status.eq(WiringStatus::Failed))
        .order_by(ConnectionRegion::region.asc())
        .get()
        .await?;

    Ok(failed
        .into_iter()
        .map(|region| format!("{}: {}", region.region, region.wiring_error.unwrap_or_default()))
        .collect())
}

impl RegionCard {
    fn new(region: WorkspaceRegion) -> Option<Self> {
        let account: &ConnectionRegion = region.connection_region.try_loaded()?;
        let (max_24h, max_rate) = (
            region.daily_quota.map_or(account.max_24h, f64::from),
            region.max_rate.unwrap_or(account.max_rate),
        );

        Some(Self {
            access: account.status,
            sent_24h: account.sent_24h,
            region: region.region,
            status: region.status,
            error: region.provision_error,
            max_24h,
            max_rate,
        })
    }
}
