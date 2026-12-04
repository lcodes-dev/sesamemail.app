use app::http::handlers::admin::{operator_acceptances, platform_connection};
use app::models::{AwsConnection, ConnectionStatus, OPERATOR_STATEMENT_VERSION, PlatformRole, User};
use laravel::model::create;
use laravel::testing::prelude::*;
use serde_json::json;

async fn ready_connection() -> laravel::Result<AwsConnection> {
    create!(AwsConnection::factory() {
        status: ConnectionStatus::Ready,
        account_id: Some("123456789012".to_owned()),
    })
    .await
}

#[laravel::test]
async fn owners_turn_on_tenant_serving_by_accepting_the_statement(app: Application) -> laravel::Result<()> {
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;
    let connection = ready_connection().await?;

    app.post(route!(operator_acceptances::store)?)
        .acting_as(&admin)
        .json(json!({ "aws_connection_id": connection.id, "accepted": true }))
        .await
        .assert_redirect_to(route!(platform_connection::show)?);

    assert!(AwsConnection::find_or_fail(connection.id).await?.serves_tenants);
    app.assert_database_has(
        "operator_acceptances",
        json!({ "user_id": admin.id, "aws_connection_id": connection.id, "statement_version": OPERATOR_STATEMENT_VERSION }),
    )
    .await;
    app.assert_database_has(
        "audit_logs",
        json!({ "action": "tenants.serving_enabled", "actor_type": "platform_admin", "actor_id": admin.id }),
    )
    .await;

    Ok(())
}

#[laravel::test]
async fn serving_needs_the_statement_accepted(app: Application) -> laravel::Result<()> {
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;
    let connection = ready_connection().await?;

    app.post(route!(operator_acceptances::store)?)
        .acting_as(&admin)
        .json(json!({ "aws_connection_id": connection.id, "accepted": false }))
        .await
        .assert_invalid(&["accepted"]);

    assert!(!AwsConnection::find_or_fail(connection.id).await?.serves_tenants);

    Ok(())
}

#[laravel::test]
async fn only_one_account_serves_tenants(app: Application) -> laravel::Result<()> {
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;
    create!(AwsConnection::factory() {
        status: ConnectionStatus::Ready,
        serves_tenants: true,
    })
    .await?;
    let other = ready_connection().await?;

    app.post(route!(operator_acceptances::store)?)
        .acting_as(&admin)
        .json(json!({ "aws_connection_id": other.id, "accepted": true }))
        .await
        .assert_invalid(&["aws_connection_id"]);

    Ok(())
}

#[laravel::test]
async fn support_staff_can_look_but_not_turn_serving_on(app: Application) -> laravel::Result<()> {
    let support = User::factory().platform(PlatformRole::Support).create().await?;
    let connection = ready_connection().await?;

    app.get(route!(platform_connection::show)?)
        .acting_as(&support)
        .await
        .assert_inertia()
        .component("admin/PlatformConnection")
        .has_count("connections", 1)
        .equals("can_operate", false);
    app.post(route!(operator_acceptances::store)?)
        .acting_as(&support)
        .json(json!({ "aws_connection_id": connection.id, "accepted": true }))
        .await
        .assert_forbidden();

    let member = User::factory().create().await?;
    app.get(route!(platform_connection::show)?)
        .acting_as(&member)
        .await
        .assert_not_found();

    Ok(())
}
