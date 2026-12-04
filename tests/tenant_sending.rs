use app::http::handlers::suppressions;
use app::jobs::SendMessage;
use app::models::{
    ApiKey, IdentityKind, IdentityStatus, Message, MessageState, Role, Scope, SendingStatus, Workspace, WorkspaceMode,
    WorkspaceRegion,
};
use app::services::aws::{FakeAws, SesGateway, TenantSending};
use app::testing::{identity, member, tenant_region};
use app::workflows::VerifyIdentity;
use laravel::model::update;
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

struct Tenant {
    workspace: Workspace,
    region: WorkspaceRegion,
    key: String,
}

/// A tenant with acme.io verified, and associated with its SES tenant unless `associate` is false.
async fn tenant(app: &Application, associate: bool) -> laravel::Result<Tenant> {
    let (user, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        mode: WorkspaceMode::Tenant,
        sending_status: SendingStatus::Active,
    })
    .await?;
    let region = tenant_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    if associate {
        app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    }
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;

    Ok(Tenant { workspace, region, key })
}

async fn send(app: &Application, tenant: &Tenant) -> laravel::Result<Message> {
    app.post("/v1/send")
        .token(&tenant.key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);

    tenant.workspace.messages().first_or_fail().await
}

#[laravel::test]
async fn tenant_sends_name_their_ses_tenant(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let tenant = tenant(&app, true).await?;
    let message = send(&app, &tenant).await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Accepted);

    Ok(())
}

#[laravel::test]
async fn ses_refuses_an_identity_the_tenant_doesnt_have(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let tenant = tenant(&app, false).await?;
    let message = send(&app, &tenant).await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Rejected);
    assert_eq!(
        message.state_reason.as_deref(),
        Some("ses_rejected:BadRequestException")
    );

    Ok(())
}

#[laravel::test]
async fn a_tenant_aws_disabled_is_refused_at_admission(app: Application) -> laravel::Result<()> {
    let tenant = tenant(&app, true).await?;
    let mut region = tenant.region;
    update!(region {
        ses_tenant_aws_status: Some(TenantSending::Disabled)
    })
    .await?;

    app.post("/v1/send")
        .token(&tenant.key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(409)
        .assert_json_path("error.code", "region");

    Ok(())
}

#[laravel::test]
async fn tenant_bounces_suppress_in_the_workspace_only(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let tenant = tenant(&app, true).await?;
    app.post("/v1/send")
        .token(&tenant.key)
        .json(json!({ "from": "hello@acme.io", "to": ["bounce@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);
    let message = tenant.workspace.messages().first_or_fail().await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();
    app.tick("ses.ingest").await?;

    assert!(tenant.workspace.suppressions().exists().await?);
    let target = app::models::AwsConnection::serving()
        .await?
        .unwrap()
        .target("eu-west-1");
    let fake = app.resolve::<FakeAws>().await;
    assert!(fake.account_suppressions(&target).await?.is_empty());

    Ok(())
}

#[laravel::test]
async fn a_suspended_workspace_is_read_only(app: Application) -> laravel::Result<()> {
    let (user, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        sending_status: SendingStatus::Suspended
    })
    .await?;

    app.get(route!(suppressions::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok();
    app.post(route!(suppressions::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "email": "someone@example.com" }))
        .await
        .assert_forbidden();
    assert!(!workspace.suppressions().exists().await?);

    Ok(())
}
