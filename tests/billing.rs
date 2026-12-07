use app::billing::{self, Admit};
use app::http::handlers::{billing_portals, checkouts, dashboard, settings};
use app::models::{
    ApiKey, BillingSubscription, IdentityKind, IdentityStatus, Membership, Plan, Role, SubscriptionStatus, UsageRecord,
    User, Workspace,
};
use app::testing::{identity, member, sending_region};
use hmac::{Hmac, KeyInit, Mac};
use laravel::Application;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::str;
use laravel::testing::TestResponse;
use laravel::testing::prelude::*;
use serde_json::{Value, json};
use sha2::Sha256;

const SECRET: &str = "whsec_test";

fn billed_app() -> Application {
    app::testing::configure()
        .with_envs([
            ("BILLING", "creem"),
            ("CREEM_API_KEY", "creem_test_key"),
            ("CREEM_WEBHOOK_SECRET", SECRET),
            ("CREEM_PRODUCT_OWN_AWS", "prod_own"),
            ("CREEM_PRODUCT_MANAGED", "prod_managed"),
        ])
        .create()
}

fn sign(body: &str) -> String {
    let mut mac = Hmac::<Sha256>::new_from_slice(SECRET.as_bytes()).unwrap();
    mac.update(body.as_bytes());
    hex::encode(mac.finalize().into_bytes())
}

async fn deliver(app: &Application, event: Value) -> TestResponse {
    let body = event.to_string();
    app.post("/webhooks/creem")
        .header("content-type", "application/json")
        .header("creem-signature", sign(&body))
        .body(body)
        .await
}

fn subscription_event(id: &str, kind: &str, workspace: &Workspace, status: &str) -> Value {
    json!({
        "id": id,
        "eventType": kind,
        "created_at": 1_765_000_000_000_i64,
        "object": {
            "id": "sub_1",
            "status": status,
            "product": { "id": "prod_own" },
            "customer": { "id": "cus_1" },
            "current_period_start_date": "2026-12-01T00:00:00Z",
            "current_period_end_date": "2027-01-01T00:00:00Z",
            "metadata": { "workspace_id": workspace.id },
        },
    })
}

async fn subscribe(workspace: &Workspace, status: SubscriptionStatus) -> laravel::Result<BillingSubscription> {
    create!(BillingSubscription {
        workspace_id: workspace.id,
        plan: Plan::Managed,
        status: status,
        creem_subscription_id: Some("sub_1".to_owned()),
        creem_customer_id: Some("cus_1".to_owned()),
        product_id: "prod_managed",
        current_period_start: Some(laravel::now().timestamp()),
        current_period_end: None,
        past_due_since: None,
    })
    .await
}

async fn status_of(workspace: &Workspace) -> laravel::Result<Option<SubscriptionStatus>> {
    Ok(BillingSubscription::of(workspace)
        .await?
        .map(|subscription| subscription.status))
}

#[laravel::test]
async fn billing_off_shows_nothing_and_never_blocks(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;

    assert_eq!(billing::admit(&workspace, str::uuid7(), 10).await?, Admit::Permit);
    app.get(route!(settings::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing", Value::Null);
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing", Value::Null);
    app.post("/webhooks/creem").body("{}").await.assert_not_found();
    app.post(route!(checkouts::store, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn webhooks_need_creems_signature(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let body = subscription_event("evt_1", "subscription.active", &workspace, "active").to_string();

    app.post("/webhooks/creem")
        .header("creem-signature", sign(&body.replace("active", "paused")))
        .body(body)
        .await
        .assert_status(401);

    assert_eq!(status_of(&workspace).await?, None);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_completed_checkout_lets_the_workspace_send(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    assert!(!billing::can_send(&workspace).await?);

    let subscription = subscription_event("evt_0", "subscription.active", &workspace, "active")["object"].clone();
    deliver(
        &app,
        json!({
            "id": "evt_1",
            "eventType": "checkout.completed",
            "object": { "id": "ch_1", "subscription": subscription, "metadata": { "workspace_id": workspace.id } },
        }),
    )
    .await
    .assert_ok();

    let subscription = BillingSubscription::of(&workspace).await?.unwrap();
    assert_eq!(subscription.status, SubscriptionStatus::Active);
    assert_eq!(subscription.plan, Plan::OwnAws);
    assert_eq!(subscription.creem_customer_id.as_deref(), Some("cus_1"));
    assert!(billing::can_send(&workspace).await?);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn subscription_events_move_the_workspace_between_states(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let steps = [
        ("subscription.paid", "active", SubscriptionStatus::Active, true),
        ("subscription.paused", "paused", SubscriptionStatus::Paused, false),
        ("subscription.update", "active", SubscriptionStatus::Active, true),
        ("subscription.canceled", "canceled", SubscriptionStatus::Canceled, true),
        ("subscription.expired", "expired", SubscriptionStatus::Expired, false),
    ];

    for (index, (kind, status, expected, sends)) in steps.into_iter().enumerate() {
        let mut event = subscription_event(&format!("evt_{index}"), kind, &workspace, status);
        event["object"]["current_period_end_date"] = json!("2099-01-01T00:00:00Z");
        deliver(&app, event).await.assert_ok();

        assert_eq!(status_of(&workspace).await?, Some(expected), "after {kind}");
        assert_eq!(billing::can_send(&workspace).await?, sends, "after {kind}");
    }

    deliver(
        &app,
        json!({ "id": "evt_dispute", "eventType": "dispute.created", "object": { "subscription": { "id": "sub_1" } } }),
    )
    .await
    .assert_ok();
    assert_eq!(status_of(&workspace).await?, Some(SubscriptionStatus::Disputed));

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_failed_payment_leaves_a_week_of_grace(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;
    deliver(
        &app,
        subscription_event("evt_1", "subscription.active", &workspace, "active"),
    )
    .await;

    deliver(
        &app,
        subscription_event("evt_2", "subscription.update", &workspace, "past_due"),
    )
    .await
    .assert_ok();
    assert!(billing::can_send(&workspace).await?);
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.can_send", true)
        .has("billing.subscription.past_due_since");

    deliver(
        &app,
        subscription_event("evt_3", "subscription.update", &workspace, "unpaid"),
    )
    .await
    .assert_ok();
    app.travel(8.days());
    assert!(!billing::can_send(&workspace).await?);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_redelivered_event_changes_nothing(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    deliver(
        &app,
        subscription_event("evt_1", "subscription.active", &workspace, "active"),
    )
    .await;
    deliver(
        &app,
        subscription_event("evt_2", "subscription.paused", &workspace, "paused"),
    )
    .await;

    deliver(
        &app,
        subscription_event("evt_1", "subscription.active", &workspace, "active"),
    )
    .await
    .assert_ok();

    assert_eq!(status_of(&workspace).await?, Some(SubscriptionStatus::Paused));

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn an_api_send_without_a_subscription_is_refused(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;

    app.post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(402)
        .assert_json_path("error.code", "billing_required");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn managed_sends_are_counted_once_and_test_sends_not_at_all(_app: Application) -> laravel::Result<()> {
    let workspace = Workspace::factory().tenant().create().await?;
    subscribe(&workspace, SubscriptionStatus::Active).await?;
    let reference = str::uuid7();

    assert_eq!(billing::admit(&workspace, reference, 3).await?, Admit::Permit);
    billing::admit(&workspace, reference, 3).await?;
    billing::admit(&workspace, str::uuid7(), 0).await?;

    let records = UsageRecord::all().await?;
    assert_eq!(records.len(), 1);
    assert_eq!(records[0].emails, 3);

    billing::release(reference).await?;
    assert_eq!(UsageRecord::all().await?.len(), 0);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn usage_is_reported_under_one_id_across_retries(_app: Application) -> laravel::Result<()> {
    let http = client::fake().with("api.creem.io/*", client::sequence().push(500).push(202));
    let workspace = Workspace::factory().tenant().create().await?;
    subscribe(&workspace, SubscriptionStatus::Active).await?;
    billing::admit(&workspace, str::uuid7(), 2).await?;
    billing::admit(&workspace, str::uuid7(), 5).await?;

    assert!(billing::report_usage().await.is_err());
    billing::report_usage().await?;
    billing::report_usage().await?;

    let sent = http.sent();
    assert_eq!(sent.len(), 2);
    let events: Vec<Value> = sent
        .iter()
        .map(|request| request.json::<Value>().unwrap()["events"][0].clone())
        .collect();
    assert_eq!(events[0]["event_id"], events[1]["event_id"]);
    assert_eq!(events[1]["customer_id"], "cus_1");
    assert_eq!(events[1]["properties"]["emails"], 7);
    assert!(
        UsageRecord::all()
            .await?
            .iter()
            .all(|record| record.reported_at.is_some())
    );

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn owners_check_out_and_manage_billing_on_creem(app: Application) -> laravel::Result<()> {
    let http = client::fake()
        .with(
            "api.creem.io/v1/checkouts",
            json!({ "checkout_url": "https://checkout.creem.io/ch_1" }),
        )
        .with(
            "api.creem.io/v1/customers/billing",
            json!({ "customer_portal_link": "https://creem.io/portal/cus_1" }),
        );
    let (owner, workspace) = member(Role::Owner).await?;

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.plan", "own_aws")
        .equals("billing.can_send", false);
    app.post(route!(checkouts::store, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_redirect_to("https://checkout.creem.io/ch_1");
    http.assert_sent(|request| {
        let body = request.json::<Value>().unwrap();
        request.has_header("x-api-key", "creem_test_key")
            && body["product_id"] == "prod_own"
            && body["metadata"]["workspace_id"] == json!(workspace.id)
    });

    subscribe(&workspace, SubscriptionStatus::Active).await?;
    app.post(route!(billing_portals::store, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_redirect_to("https://creem.io/portal/cus_1");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn only_the_owner_sees_billing(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let admin = User::factory().create().await?;
    Membership::factory()
        .role(Role::Admin)
        .for_(Membership::user, &admin)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&admin)
        .await
        .assert_inertia()
        .equals("billing", Value::Null);
    app.post(route!(checkouts::store, &workspace)?)
        .acting_as(&admin)
        .await
        .assert_forbidden();

    Ok(())
}
