use app::guardrails::pause_unhealthy;
use app::http::handlers::{dashboard, sending_pause};
use app::models::{Membership, Role, SendingStatus, User, Workspace};
use app::testing::{member, sending_region};
use laravel::db;
use laravel::testing::prelude::*;
use serde_json::json;

async fn sender() -> laravel::Result<Workspace> {
    let workspace = Workspace::factory().create().await?;
    sending_region(&workspace, "eu-west-1").await?;

    Ok(workspace)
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
async fn a_workspace_over_the_bounce_guardrail_is_paused(app: Application) -> laravel::Result<()> {
    let workspace = sender().await?;
    week(&workspace, 1000, 78, 0).await?;

    pause_unhealthy().await?;

    let workspace = Workspace::find_or_fail(workspace.id).await?;
    assert_eq!(workspace.sending_status, SendingStatus::Paused);
    let note = workspace.status_note.unwrap();
    assert!(note.starts_with("Auto-paused "));
    assert!(note.ends_with("bounce rate 7.8% exceeded the 5% guardrail"));
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "workspace.paused", "actor_type": "system", "workspace_id": workspace.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn complaints_pause_too(_app: Application) -> laravel::Result<()> {
    let workspace = sender().await?;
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
async fn small_and_healthy_senders_are_left_alone(_app: Application) -> laravel::Result<()> {
    let small = sender().await?;
    week(&small, 100, 50, 0).await?;
    let healthy = sender().await?;
    week(&healthy, 1000, 10, 0).await?;

    pause_unhealthy().await?;

    for workspace in [small, healthy] {
        let workspace = Workspace::find_or_fail(workspace.id).await?;
        assert_eq!(workspace.sending_status, SendingStatus::Active);
    }

    Ok(())
}

#[laravel::test]
async fn owners_see_the_pause_and_resume_sending(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;
    sending_region(&workspace, "eu-west-1").await?;
    week(&workspace, 1000, 78, 0).await?;
    pause_unhealthy().await?;
    let developer = User::factory().create().await?;
    Membership::factory()
        .for_(Membership::user, &developer)
        .for_(Membership::workspace, &workspace)
        .role(Role::Developer)
        .create()
        .await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .has("paused")
        .equals("can_resume", true);
    app.delete(route!(sending_pause::destroy, &workspace)?)
        .acting_as(&developer)
        .await
        .assert_forbidden();
    app.delete(route!(sending_pause::destroy, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_redirect();

    let workspace = Workspace::find_or_fail(workspace.id).await?;
    assert_eq!(workspace.sending_status, SendingStatus::Active);
    assert_eq!(workspace.status_note, None);

    Ok(())
}
