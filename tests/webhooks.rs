use std::net::IpAddr;

use app::http::handlers::webhooks;
use app::models::{ApiKey, DeliveryStatus, IdentityKind, IdentityStatus, Role, Webhook, WebhookDelivery, Workspace};
use app::testing::{identity, member, sending_region};
use laravel::db;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

async fn endpoint(workspace: &Workspace, url: &str, event_types: &[&str]) -> laravel::Result<Webhook> {
    create!(Webhook {
        workspace_id: workspace.id,
        url: url,
        event_types: db::Json(event_types.iter().map(|event_type| event_type.to_string()).collect()),
        enabled: true,
    })
    .await
}

#[laravel::test]
async fn subscribed_endpoints_get_signed_events(app: Application) -> laravel::Result<()> {
    let http = client::fake().with("hooks.acme.io/*", 200);
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    endpoint(&workspace, "https://hooks.acme.io/deliveries", &["delivery"]).await?;
    endpoint(&workspace, "https://hooks.acme.io/bounces", &["bounce"]).await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;

    app.post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello", "client_ref": "order-42" }))
        .await
        .assert_status(202);
    app.tick("ses.ingest").await?;

    http.assert_sent_count(1);
    http.assert_sent(|request| {
        request.url() == "https://hooks.acme.io/deliveries"
            && request.data()["type"] == "delivery"
            && request.data()["data"]["client_ref"] == "order-42"
            && request
                .header("sesame-signature")
                .is_some_and(|signature| signature.starts_with("t=") && signature.contains(",v1="))
    });
    let delivery = WebhookDelivery::query().first_or_fail().await?;
    assert_eq!(delivery.status, DeliveryStatus::Delivered);

    Ok(())
}

#[laravel::test]
async fn a_failed_delivery_is_retried_by_the_job(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let _http = client::fake().with("hooks.acme.io/*", 502);
    let (user, workspace) = member(Role::Owner).await?;
    let target = endpoint(&workspace, "https://hooks.acme.io/events", &["delivery"]).await?;
    let delivery = app::webhooks::queue(&workspace, &target, "delivery", None, json!({})).await?;

    app.job(app::jobs::DeliverWebhook {
        delivery_id: delivery.id,
    })
    .await
    .assert_failed();

    let delivery = WebhookDelivery::find_or_fail(delivery.id).await?;
    assert_eq!(delivery.attempts, 1);
    assert_eq!(delivery.response_code, Some(502));
    app.get(route!(app::http::handlers::dashboard::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("failing_webhooks.0.waiting", 1);
    app.get(route!(webhooks::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("endpoints.0.waiting", 1)
        .equals("endpoints.0.last_code", 502)
        .has("endpoints.0.waiting_since");

    Ok(())
}

#[laravel::test]
async fn after_a_rotation_both_secrets_sign_for_a_day(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let first = app::models::WebhookSecret::of(workspace.id).await?.signing();

    app.post(route!(webhooks::secret_rotations::store, &workspace)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    let rotated = app::models::WebhookSecret::of(workspace.id).await?.signing();
    assert_eq!(rotated.len(), 2);
    assert_eq!(rotated[1], first[0]);
    assert_eq!(app::webhooks::signature(&rotated, 1, "{}").matches("v1=").count(), 2);
    app.get(route!(webhooks::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("secret", rotated[0].as_str())
        .has("rotated_at");
    let manager = app::models::User::factory().create().await?;
    app::models::Membership::factory()
        .role(Role::CampaignManager)
        .for_(app::models::Membership::user, &manager)
        .for_(app::models::Membership::workspace, &workspace)
        .create()
        .await?;
    app.get(route!(webhooks::index, &workspace)?)
        .acting_as(&manager)
        .await
        .assert_inertia()
        .equals("secret", serde_json::Value::Null);

    app.travel(laravel::time::SignedDuration::from_hours(25));
    assert_eq!(app::models::WebhookSecret::of(workspace.id).await?.signing().len(), 1);

    Ok(())
}

#[laravel::test]
async fn endpoints_need_https_and_a_member_who_may_manage_sending(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;
    let (viewer, _) = member(Role::CampaignManager).await?;
    app::models::Membership::factory()
        .role(Role::CampaignManager)
        .for_(app::models::Membership::user, &viewer)
        .for_(app::models::Membership::workspace, &workspace)
        .create()
        .await?;
    let body = |url: &str| json!({ "url": url, "event_types": ["delivery"] });

    app.post(route!(webhooks::store, &workspace)?)
        .acting_as(&viewer)
        .json(body("https://hooks.acme.io"))
        .await
        .assert_forbidden();
    app.post(route!(webhooks::store, &workspace)?)
        .acting_as(&owner)
        .json(body("http://hooks.acme.io"))
        .await
        .assert_status(422);
    app.post(route!(webhooks::store, &workspace)?)
        .acting_as(&owner)
        .json(body("https://hooks.acme.io"))
        .await
        .assert_redirect();

    assert_eq!(workspace.webhooks().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn other_workspaces_endpoints_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (_, other) = member(Role::Owner).await?;
    let theirs = endpoint(&other, "https://hooks.other.io", &["delivery"]).await?;

    app.delete(route!(webhooks::destroy, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[test]
fn private_and_internal_addresses_are_refused() {
    for private in [
        "127.0.0.1",
        "10.0.0.8",
        "192.168.1.1",
        "169.254.169.254",
        "100.64.0.1",
        "::1",
        "fd00::1",
        "::ffff:10.0.0.1",
    ] {
        assert!(
            !app::webhooks::is_public(private.parse::<IpAddr>().unwrap()),
            "{private}"
        );
    }
    assert!(app::webhooks::is_public("93.184.216.34".parse().unwrap()));
}

#[laravel::test]
async fn send_outcomes_reach_webhooks_too(app: Application) -> laravel::Result<()> {
    let http = client::fake().with("hooks.acme.io/*", 200);
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    endpoint(
        &workspace,
        "https://hooks.acme.io/sends",
        &["message.accepted", "message.rejected"],
    )
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;

    for to in ["a@example.com", "b+reject@example.com"] {
        app.post("/v1/send")
            .token(&key)
            .json(json!({ "from": "hello@acme.io", "to": [to], "subject": "Hi", "text": "Hello" }))
            .await
            .assert_status(202);
    }

    http.assert_sent(|request| request.data()["type"] == "message.accepted");
    http.assert_sent(|request| {
        request.data()["type"] == "message.rejected"
            && request.data()["data"]["state_reason"] == "ses_rejected:MessageRejected"
    });

    Ok(())
}
