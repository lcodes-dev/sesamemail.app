use app::guardrails::{pause_unhealthy, sync_tenant_statuses};
use app::models::{SendingStatus, Workspace, WorkspaceRegion};
use app::services::aws::{FakeAws, TenantSending};
use app::testing::{sending_region, tenant_region};
use laravel::db;
use laravel::model::update;
use laravel::testing::prelude::*;
use serde_json::json;

async fn tenant() -> laravel::Result<(Workspace, WorkspaceRegion)> {
    let mut workspace = Workspace::factory().tenant().create().await?;
    update!(workspace {
        sending_status: SendingStatus::Active
    })
    .await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;

    Ok((workspace, region))
}

async fn week(workspace: &Workspace, sent: i64, bounced: i64, complained: i64) -> laravel::Result<()> {
    let (workspace_id, day) = (workspace.id, laravel::time::today());
    for (metric, count) in [("sent", sent), ("bounced", bounced), ("complained", complained)] {
        db::query!(
            "INSERT INTO usage_daily (workspace_id, region, day, metric, count)
             VALUES ({workspace_id}, 'eu-west-1', {day}, {metric}, {count})"
        )
        .statement()
        .await?;
    }

    Ok(())
}

#[laravel::test]
async fn a_tenant_over_the_bounce_guardrail_is_paused(app: Application) -> laravel::Result<()> {
    let (workspace, region) = tenant().await?;
    week(&workspace, 1000, 78, 0).await?;

    pause_unhealthy().await?;

    let workspace = Workspace::find_or_fail(workspace.id).await?;
    assert_eq!(workspace.sending_status, SendingStatus::Paused);
    let note = workspace.status_note.unwrap();
    assert!(note.starts_with("Auto-paused "));
    assert!(note.ends_with("bounce rate 7.8% exceeded the 5% guardrail"));
    let fake = app.resolve::<FakeAws>().await;
    let status = fake.tenant_status("eu-west-1", region.ses_tenant_name.as_deref().unwrap());
    assert_eq!(status.unwrap().customer, TenantSending::Disabled);
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "tenant.status_changed", "actor_type": "system", "workspace_id": workspace.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn complaints_pause_too(_app: Application) -> laravel::Result<()> {
    let (workspace, _) = tenant().await?;
    week(&workspace, 1000, 0, 2).await?;

    pause_unhealthy().await?;

    let workspace = Workspace::find_or_fail(workspace.id).await?;
    assert!(
        workspace
            .status_note
            .unwrap()
            .ends_with("complaint rate 0.2% exceeded the 0.1% guardrail")
    );

    Ok(())
}

#[laravel::test]
async fn small_senders_healthy_senders_and_byo_are_left_alone(_app: Application) -> laravel::Result<()> {
    let (small, _) = tenant().await?;
    week(&small, 100, 50, 0).await?;
    let (healthy, _) = tenant().await?;
    week(&healthy, 1000, 10, 0).await?;
    let byo = Workspace::factory().create().await?;
    sending_region(&byo, "eu-west-1").await?;
    week(&byo, 1000, 100, 0).await?;

    pause_unhealthy().await?;

    for workspace in [small, healthy, byo] {
        let workspace = Workspace::find_or_fail(workspace.id).await?;
        assert_eq!(workspace.sending_status, SendingStatus::Active);
    }

    Ok(())
}

#[laravel::test]
async fn aws_pausing_a_tenant_shows_up_on_its_region(app: Application) -> laravel::Result<()> {
    let (_, region) = tenant().await?;
    app.resolve::<FakeAws>()
        .await
        .disable_tenant_by_aws("eu-west-1", region.ses_tenant_name.as_deref().unwrap());

    sync_tenant_statuses().await?;

    let region = WorkspaceRegion::find_or_fail(region.id).await?;
    assert_eq!(region.ses_tenant_aws_status, Some(TenantSending::Disabled));

    Ok(())
}
