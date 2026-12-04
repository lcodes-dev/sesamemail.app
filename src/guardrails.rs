use laravel::db;
use laravel::model::update;
use laravel::str::Uuid;
use laravel::time::SignedDuration;

use crate::actions::tenants;
use crate::models::{
    ActorType, AwsConnection, PolicyParameter, SendingStatus, Workspace, WorkspaceMode, WorkspaceRegion,
};
use crate::services::aws::SesGateway;
use crate::services::aws::limiter::Throttled;

#[derive(db::FromRow)]
struct Week {
    workspace_id: Uuid,
    sent: i64,
    bounced: i64,
    complained: i64,
}

/// Pauses workspaces whose last 7 days bounced or complained past the guardrail. Never resumes them: a person does.
pub async fn pause_unhealthy() -> laravel::Result<()> {
    if !PolicyParameter::current::<bool>("guardrail.enabled").await? {
        return Ok(());
    }
    let applies_to_byo: bool = PolicyParameter::current("guardrail.applies_to_byo").await?;
    let min_volume: i64 = PolicyParameter::current("guardrail.min_volume").await?;
    let bounce_limit: f64 = PolicyParameter::current("guardrail.bounce_rate_pause").await?;
    let complaint_limit: f64 = PolicyParameter::current("guardrail.complaint_rate_pause").await?;

    let since = laravel::time::today() - SignedDuration::from_hours(6 * 24);
    let weeks = db::query!(
        "SELECT workspace_id,
            COALESCE(SUM(count) FILTER (WHERE metric = 'sent'), 0)::bigint AS sent,
            COALESCE(SUM(count) FILTER (WHERE metric = 'bounced'), 0)::bigint AS bounced,
            COALESCE(SUM(count) FILTER (WHERE metric = 'complained'), 0)::bigint AS complained
         FROM usage_daily WHERE day >= {since} GROUP BY workspace_id"
    )
    .select_as::<Week>()
    .await?;

    for week in weeks.into_iter().filter(|week| week.sent >= min_volume) {
        let (bounce_rate, complaint_rate) = (
            week.bounced as f64 / week.sent as f64,
            week.complained as f64 / week.sent as f64,
        );
        let reason = if bounce_rate >= bounce_limit {
            format!(
                "bounce rate {} exceeded the {} guardrail",
                percent(bounce_rate),
                percent(bounce_limit)
            )
        } else if complaint_rate >= complaint_limit {
            format!(
                "complaint rate {} exceeded the {} guardrail",
                percent(complaint_rate),
                percent(complaint_limit)
            )
        } else {
            continue;
        };

        let mut workspace = Workspace::find_or_fail(week.workspace_id).await?;
        let sending = matches!(workspace.sending_status, SendingStatus::Sandbox | SendingStatus::Active);
        if !sending || (workspace.mode == WorkspaceMode::Byo && !applies_to_byo) {
            continue;
        }
        let note = format!("Auto-paused {} · {reason}", laravel::time::today());
        tenants::change_status(
            &mut workspace,
            SendingStatus::Paused,
            Some(note),
            (ActorType::System, None),
        )
        .await?;
    }

    Ok(())
}

/// Reads what AWS itself set on each SES tenant, least recently checked first, until the control plane is busy.
pub async fn sync_tenant_statuses() -> laravel::Result<()> {
    let ses = laravel::resolve::<dyn SesGateway>().await?;
    let regions = WorkspaceRegion::query()
        .filter(WorkspaceRegion::ses_tenant_arn.is_not_null())
        .order_by(WorkspaceRegion::updated_at.asc())
        .get()
        .await?;

    for mut region in regions {
        let connection_region = region.connection_region().first_or_fail().await?;
        let target = AwsConnection::find_or_fail(connection_region.aws_connection_id)
            .await?
            .target(&region.region);
        let tenant_arn = region.ses_tenant_arn.clone().unwrap_or_default();

        let status = match ses.tenant_status(&target, &tenant_arn).await {
            Ok(status) => status,
            Err(error) if error.is::<Throttled>() => return Ok(()),
            Err(error) => return Err(error),
        };
        update!(region {
            ses_tenant_aws_status: Some(status.aws),
            updated_at: laravel::now(),
        })
        .await?;
    }

    Ok(())
}

fn percent(rate: f64) -> String {
    format!("{}%", format!("{:.1}", rate * 100.0).trim_end_matches(".0"))
}
