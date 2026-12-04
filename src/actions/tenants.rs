use laravel::db;
use laravel::model::{create, update};
use laravel::str::Uuid;
use laravel::validation::invalid;

use crate::actions::invitations;
use crate::models::{
    ActorType, Audit, AwsConnection, ConnectionRegion, LimitRequest, LimitRequestKind, LimitRequestStatus,
    PolicyParameter, Role, SendingStatus, User, Workspace, WorkspaceMode, WorkspaceRegion, WorkspaceRegionStatus,
};
use crate::services::aws::{SesGateway, Target, TenantSending};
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

/// Changes a tenant region's daily quota within what the AWS account sends; any change takes it out of the sandbox.
pub async fn set_quota(workspace: &mut Workspace, region: &mut WorkspaceRegion, quota: i32) -> laravel::Result<()> {
    let max_24h = region.connection_region().first_or_fail().await?.max_24h;
    if f64::from(quota) > max_24h {
        invalid!(quota => format!("The AWS account only sends {max_24h} a day in {}.", region.region));
    }

    update!(region {
        daily_quota: Some(quota)
    })
    .await?;
    if workspace.sending_status == SendingStatus::Sandbox {
        update!(workspace {
            sending_status: SendingStatus::Active
        })
        .await?;
    }

    Ok(())
}

pub struct LimitAsk<'a> {
    pub region: &'a str,
    pub requested_quota: i32,
    pub use_case: &'a str,
}

/// Leaving the sandbox always needs a person; a later increase up to `tenant.max_quota_without_review` doesn't.
pub async fn request_limit(user: &User, workspace: &Workspace, ask: LimitAsk<'_>) -> laravel::Result<LimitRequest> {
    let Some(region) = workspace
        .regions()
        .filter(WorkspaceRegion::region.eq(ask.region))
        .first()
        .await?
    else {
        invalid!(region => format!("{} isn't a region of this workspace.", ask.region));
    };
    let pending = LimitRequest::query()
        .filter(
            LimitRequest::workspace_id.eq(workspace.id)
                & LimitRequest::region.eq(ask.region)
                & LimitRequest::status.eq(LimitRequestStatus::Pending),
        )
        .exists()
        .await?;
    if pending {
        invalid!(region => format!("There's already a request under review for {}.", ask.region));
    }
    let current_quota = region.daily_quota.unwrap_or(0);
    if ask.requested_quota <= current_quota {
        invalid!(requested_quota => format!("Ask for more than today's {current_quota} a day."));
    }
    let kind = match workspace.sending_status {
        SendingStatus::Sandbox => LimitRequestKind::LeaveSandbox,
        _ => LimitRequestKind::Increase,
    };

    let mut request = create!(LimitRequest {
        workspace_id: workspace.id,
        region: ask.region,
        kind: kind,
        current_quota: current_quota,
        requested_quota: ask.requested_quota,
        use_case: ask.use_case,
        status: LimitRequestStatus::Pending,
        created_by: Some(user.id),
    })
    .await?;
    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("limit_request", request.id.to_string())),
        summary: serde_json::json!({ "region": ask.region, "requested_quota": ask.requested_quota }),
        ..Audit::new((ActorType::User, Some(user.id)), "limit_request.created")
    }
    .record()
    .await?;

    let max_without_review: i32 = PolicyParameter::current("tenant.max_quota_without_review").await?;
    let max_24h = region.connection_region().first_or_fail().await?.max_24h;
    if kind == LimitRequestKind::Increase
        && ask.requested_quota <= max_without_review
        && f64::from(ask.requested_quota) <= max_24h
    {
        decide(&mut request, None, Decision::Approve(ask.requested_quota), None).await?;
    }

    Ok(request)
}

pub enum Decision {
    Approve(i32),
    Deny,
}

/// `admin` is `None` when the request was approved automatically.
pub async fn decide(
    request: &mut LimitRequest,
    admin: Option<&User>,
    decision: Decision,
    note: Option<String>,
) -> laravel::Result<()> {
    if request.status != LimitRequestStatus::Pending {
        invalid!(decision => format!("{} was already decided.", request.reference()));
    }
    let mut workspace = request.workspace().first_or_fail().await?;

    db::transaction(async |_| {
        let status = match decision {
            Decision::Approve(quota) => {
                let mut region = workspace
                    .regions()
                    .filter(WorkspaceRegion::region.eq(&request.region))
                    .first_or_fail()
                    .await?;
                set_quota(&mut workspace, &mut region, quota).await?;
                LimitRequestStatus::Approved
            }
            Decision::Deny => LimitRequestStatus::Denied,
        };
        update!(request {
            status: status,
            decided_by: admin.map(|admin| admin.id),
            decided_at: Some(laravel::now()),
            decision_note: note.clone(),
        })
        .await?;

        let actor = match admin {
            Some(admin) => (ActorType::PlatformAdmin, Some(admin.id)),
            None => (ActorType::System, None),
        };
        Audit {
            workspace_id: Some(workspace.id),
            target: Some(("limit_request", request.id.to_string())),
            summary: serde_json::json!({ "status": status, "note": note }),
            ..Audit::new(actor, "limit_request.decided")
        }
        .record()
        .await
        .map(drop)
    })
    .await
}

/// Pausing or suspending also stops the SES tenant; resuming reinstates it even while AWS findings are open,
/// because a person decided to.
pub async fn change_status(
    workspace: &mut Workspace,
    status: SendingStatus,
    note: Option<String>,
    actor: (ActorType, Option<Uuid>),
) -> laravel::Result<()> {
    let sending = match status {
        SendingStatus::Paused | SendingStatus::Suspended => TenantSending::Disabled,
        SendingStatus::Sandbox | SendingStatus::Active => TenantSending::Reinstated,
    };
    let ses = laravel::resolve::<dyn SesGateway>().await?;
    for region in workspace.regions().get().await? {
        let Some(tenant_arn) = &region.ses_tenant_arn else {
            continue;
        };
        let connection_region = region.connection_region().first_or_fail().await?;
        let target = Target {
            connection: connection_region.aws_connection_id,
            region: region.region.clone(),
        };
        ses.set_tenant_sending(&target, tenant_arn, sending).await?;
    }

    let from = workspace.sending_status;
    update!(workspace {
        sending_status: status,
        status_note: note.clone(),
    })
    .await?;

    Audit {
        workspace_id: Some(workspace.id),
        target: Some(("workspace", workspace.id.to_string())),
        summary: serde_json::json!({ "from": from, "to": status, "note": note }),
        ..Audit::new(actor, "tenant.status_changed")
    }
    .record()
    .await
    .map(drop)
}
