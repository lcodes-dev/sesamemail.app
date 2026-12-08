use laravel::db;
use laravel::model::update;
use laravel::str::Uuid;
use laravel::time::SignedDuration;
use serde_json::json;

use crate::models::{ActorType, Audit, PolicyParameter, SendingStatus, Workspace};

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
        if workspace.sending_status == SendingStatus::Paused {
            continue;
        }
        let note = format!("Auto-paused {} · {reason}", laravel::time::today());
        update!(workspace {
            sending_status: SendingStatus::Paused,
            status_note: Some(note.clone()),
        })
        .await?;
        Audit {
            workspace_id: Some(workspace.id),
            summary: json!({ "note": note }),
            ..Audit::new((ActorType::System, None), "workspace.paused")
        }
        .record()
        .await?;
    }

    Ok(())
}

fn percent(rate: f64) -> String {
    format!("{}%", format!("{:.1}", rate * 100.0).trim_end_matches(".0"))
}
