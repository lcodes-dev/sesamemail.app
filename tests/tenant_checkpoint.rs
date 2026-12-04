use app::guardrails::pause_unhealthy;
use app::http::handlers::admin::tenants::{self, quotas};
use app::jobs::SendMessage;
use app::models::{
    ApiKey, AwsConnection, IdentityKind, IdentityStatus, Message, MessageState, PlatformRole, Scope, SendingStatus,
    User, Workspace,
};
use app::services::aws::{FakeAws, TenantSending};
use app::testing::{identity, serving_region};
use app::workflows::{ProvisionWorkspaceRegion, VerifyIdentity};
use laravel::db;
use laravel::model::update;
use laravel::testing::prelude::*;
use laravel::{mail, queue, workflow};
use serde_json::json;

struct Tenant {
    workspace: Workspace,
    key: String,
    domain: &'static str,
}

/// What an admin does to host a tenant, followed by what its owner does to start sending.
async fn host(app: &Application, admin: &User, name: &str, domain: &'static str) -> laravel::Result<Tenant> {
    app.post(route!(tenants::store)?)
        .acting_as(admin)
        .json(json!({ "name": name, "region": "eu-west-1", "owner_email": format!("owner@{domain}") }))
        .await
        .assert_redirect();
    let workspace = Workspace::first_where(Workspace::name.eq(name)).await?.unwrap();
    let region = workspace.regions().first_or_fail().await?;
    let connection = AwsConnection::serving().await?.unwrap();
    app.workflow(ProvisionWorkspaceRegion {
        workspace_region_id: region.id,
        credential_version: connection.credential_version,
    })
    .await
    .assert_completed();

    app.post(route!(quotas::store, &workspace)?)
        .acting_as(admin)
        .json(json!({ "region": "eu-west-1", "quota": 5000 }))
        .await
        .assert_redirect();

    let region = workspace.regions().first_or_fail().await?;
    let mut sender = identity(&region, IdentityKind::Domain, domain).await?;
    app.workflow(VerifyIdentity { identity_id: sender.id }).await;
    update!(sender {
        status: IdentityStatus::Verified
    })
    .await?;
    let owner = User::first_where(User::email.eq(format!("owner@{domain}")))
        .await?
        .unwrap();
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Send, &owner).await?;

    Ok(Tenant { workspace, key, domain })
}

async fn send(app: &Application, tenant: &Tenant) -> laravel::Result<Message> {
    app.post("/v1/send")
        .token(&tenant.key)
        .json(json!({
            "from": format!("hello@{}", tenant.domain),
            "to": ["someone@example.com"],
            "subject": "Hi",
            "text": "Hello",
        }))
        .await
        .assert_status(202);

    tenant
        .workspace
        .messages()
        .filter(Message::state.eq(MessageState::Queued))
        .first_or_fail()
        .await
}

async fn bad_week(workspace: &Workspace) -> laravel::Result<()> {
    let (workspace_id, day) = (workspace.id, laravel::time::today());
    for (metric, count) in [("sent", 1000), ("bounced", 90)] {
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
async fn a_guardrail_stops_one_tenant_while_its_neighbour_keeps_sending(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let _mail = mail::fake();
    let _queue = queue::fake();
    serving_region("eu-west-1").await?;
    let admin = User::factory().platform(PlatformRole::Owner).create().await?;
    let acme = host(&app, &admin, "Acme", "acme.io").await?;
    let globex = host(&app, &admin, "Globex", "globex.com").await?;

    for tenant in [&acme, &globex] {
        let message = send(&app, tenant).await?;
        app.job(SendMessage { message_id: message.id }).await.assert_succeeded();
        assert_eq!(Message::find_or_fail(message.id).await?.state, MessageState::Accepted);
    }

    bad_week(&acme.workspace).await?;
    pause_unhealthy().await?;

    let paused = Workspace::find_or_fail(acme.workspace.id).await?;
    assert_eq!(paused.sending_status, SendingStatus::Paused);
    let fake = app.resolve::<FakeAws>().await;
    let ses_tenant = |workspace: &Workspace| fake.tenant_status("eu-west-1", &format!("sesame-{}", workspace.slug));
    assert_eq!(ses_tenant(&acme.workspace).unwrap().customer, TenantSending::Disabled);
    assert_eq!(ses_tenant(&globex.workspace).unwrap().customer, TenantSending::Enabled);

    let held = send(&app, &acme).await?;
    app.job(SendMessage { message_id: held.id }).await.assert_released();
    assert_eq!(Message::find_or_fail(held.id).await?.state, MessageState::Queued);

    let sent = send(&app, &globex).await?;
    app.job(SendMessage { message_id: sent.id }).await.assert_succeeded();
    assert_eq!(Message::find_or_fail(sent.id).await?.state, MessageState::Accepted);
    assert_eq!(
        Workspace::find_or_fail(globex.workspace.id).await?.sending_status,
        SendingStatus::Active
    );

    Ok(())
}
