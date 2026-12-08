use app::billing;
use app::http::handlers::{billing_portals, checkouts, dashboard, settings, subscription};
use app::mail::TrialEnding;
use app::models::{
    ApiKey, BillingSubscription, IdentityKind, IdentityStatus, Interval, Membership, Plan, Role, SubscriptionStatus,
    User, Workspace,
};
use app::testing::{identity, member, sending_region};
use hmac::{Hmac, KeyInit, Mac};
use laravel::Application;
use laravel::http::client;
use laravel::mail;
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
            (
                "CREEM_PRODUCTS",
                "send_monthly=prod_send,send_yearly=prod_send_y,send_inbox_monthly=prod_inbox,\
                 send_marketing_monthly=prod_marketing,engage_monthly=prod_engage,engage_yearly=prod_engage_y",
            ),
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
            "product": { "id": "prod_send" },
            "customer": { "id": "cus_1" },
            "current_period_start_date": "2026-12-01T00:00:00Z",
            "current_period_end_date": "2027-01-01T00:00:00Z",
            "metadata": { "workspace_id": workspace.id },
        },
    })
}

/// A workspace whose trial is over, so only a subscription lets it send.
async fn after_trial(role: Role) -> laravel::Result<(User, Workspace)> {
    let (user, mut workspace) = member(role).await?;
    update!(workspace {
        trial_ends_at: Some(laravel::now().timestamp() - 1.hours())
    })
    .await?;

    Ok((user, workspace))
}

async fn subscribe(workspace: &Workspace, plan: Plan) -> laravel::Result<BillingSubscription> {
    create!(BillingSubscription {
        workspace_id: workspace.id,
        plan: plan,
        interval: Interval::Monthly,
        status: SubscriptionStatus::Active,
        creem_subscription_id: Some("sub_1".to_owned()),
        creem_customer_id: Some("cus_1".to_owned()),
        product_id: "prod_send",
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

    assert!(billing::can_send(&workspace).await?);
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
        .json(json!({ "plan": "send", "interval": "monthly" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn webhooks_need_creems_signature(app: Application) -> laravel::Result<()> {
    let (_, workspace) = after_trial(Role::Owner).await?;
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
    let (_, workspace) = after_trial(Role::Owner).await?;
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
    assert_eq!(
        (subscription.plan, subscription.interval),
        (Plan::Send, Interval::Monthly)
    );
    assert_eq!(subscription.creem_customer_id.as_deref(), Some("cus_1"));
    assert!(billing::can_send(&workspace).await?);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn subscription_events_move_the_workspace_between_states(app: Application) -> laravel::Result<()> {
    let (_, workspace) = after_trial(Role::Owner).await?;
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
    let (owner, workspace) = after_trial(Role::Owner).await?;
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
    let (_, workspace) = after_trial(Role::Owner).await?;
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
    let (user, workspace) = after_trial(Role::Owner).await?;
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
async fn owners_check_out_the_plan_they_pick(app: Application) -> laravel::Result<()> {
    let http = client::fake()
        .with(
            "api.creem.io/v1/checkouts",
            json!({ "checkout_url": "https://checkout.creem.io/ch_1" }),
        )
        .with(
            "api.creem.io/v1/customers/billing",
            json!({ "customer_portal_link": "https://creem.io/portal/cus_1" }),
        );
    let (owner, workspace) = after_trial(Role::Owner).await?;

    app.get(route!(settings::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.subscribed", false)
        .equals("billing.can_send", false);
    app.post(route!(checkouts::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "plan": "engage", "interval": "yearly" }))
        .await
        .assert_redirect_to("https://checkout.creem.io/ch_1");
    http.assert_sent(|request| {
        let body = request.json::<Value>().unwrap();
        request.has_header("x-api-key", "creem_test_key")
            && body["product_id"] == "prod_engage_y"
            && body["metadata"]["workspace_id"] == json!(workspace.id)
    });

    subscribe(&workspace, Plan::Send).await?;
    app.post(route!(billing_portals::store, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_redirect_to("https://creem.io/portal/cus_1");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn adding_an_add_on_charges_now_and_removing_one_waits(app: Application) -> laravel::Result<()> {
    let http = client::fake().with("api.creem.io/v1/subscriptions/sub_1/upgrade", json!({ "id": "sub_1" }));
    let (owner, workspace) = after_trial(Role::Owner).await?;
    subscribe(&workspace, Plan::Send).await?;

    app.put(route!(subscription::update, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "plan": "send_inbox", "interval": "monthly" }))
        .await
        .assert_redirect();
    http.assert_sent(|request| {
        let body = request.json::<Value>().unwrap();
        body["product_id"] == "prod_inbox" && body["update_behavior"] == "proration-charge-immediately"
    });
    let current = BillingSubscription::of(&workspace).await?.unwrap();
    assert_eq!(
        (current.plan, current.product_id.as_str()),
        (Plan::SendInbox, "prod_inbox")
    );

    app.put(route!(subscription::update, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "plan": "send", "interval": "monthly" }))
        .await
        .assert_redirect();
    http.assert_sent(|request| {
        let body = request.json::<Value>().unwrap();
        body["product_id"] == "prod_send" && body["update_behavior"] == "proration-none"
    });
    assert_eq!(BillingSubscription::of(&workspace).await?.unwrap().plan, Plan::Send);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_plan_change_needs_a_subscription(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let (owner, workspace) = after_trial(Role::Owner).await?;

    app.put(route!(subscription::update, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "plan": "engage", "interval": "monthly" }))
        .await
        .assert_invalid(&["plan"]);
    http.assert_nothing_sent();

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn webhooks_record_the_plan_of_the_product(app: Application) -> laravel::Result<()> {
    let (_, workspace) = after_trial(Role::Owner).await?;
    let mut event = subscription_event("evt_1", "subscription.active", &workspace, "active");
    event["object"]["product"] = json!({ "id": "prod_marketing" });

    deliver(&app, event).await.assert_ok();

    let current = BillingSubscription::of(&workspace).await?.unwrap();
    assert_eq!(
        (current.plan, current.interval),
        (Plan::SendMarketing, Interval::Monthly)
    );

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_new_workspace_sends_through_its_seven_day_trial(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;

    assert!(billing::can_send(&workspace).await?);
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.trial.days_left", 7)
        .equals("billing.trial.ended", false)
        .equals("can_manage_billing", true);

    app.travel(5.days());
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.trial.days_left", 2);

    app.travel(49.hours());
    let workspace = Workspace::find(workspace.id).await?.unwrap();
    assert!(!billing::can_send(&workspace).await?);
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.trial.ended", true)
        .equals("billing.can_send", false);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn sends_are_refused_once_the_trial_ends(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &user).await?;
    let message = json!({ "from": "hello@acme.io", "to": ["a@example.com"], "subject": "Hi", "text": "Hello" });

    app.post("/v1/send")
        .token(&key)
        .json(message.clone())
        .await
        .assert_status(202);

    app.travel(8.days());
    app.post("/v1/send")
        .token(&key)
        .json(message)
        .await
        .assert_status(402)
        .assert_json_path("error.code", "billing_required");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn subscribing_ends_the_trial_box(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = member(Role::Owner).await?;
    subscribe(&workspace, Plan::Engage).await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .equals("billing.subscribed", true)
        .equals("billing.trial", Value::Null);

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn other_roles_only_see_the_trial(app: Application) -> laravel::Result<()> {
    let (developer, workspace) = member(Role::Developer).await?;

    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .equals("can_manage_billing", false)
        .has("billing.trial");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn owners_hear_two_days_before_the_trial_ends_once(app: Application) -> laravel::Result<()> {
    let mail = mail::fake();
    let (owner, workspace) = member(Role::Owner).await?;
    let (_, subscribed) = member(Role::Owner).await?;
    subscribe(&subscribed, Plan::Send).await?;

    billing::remind_trials().await?;
    mail.assert_nothing_sent();

    app.travel(121.hours());
    billing::remind_trials().await?;
    billing::remind_trials().await?;

    mail.assert_queued_times::<TrialEnding>(1);
    mail.assert_queued_where::<TrialEnding>(|queued| {
        queued.has_to(&owner.email) && queued.mailable().workspace == workspace.name
    });

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn only_the_owner_sees_billing(app: Application) -> laravel::Result<()> {
    let (_, workspace) = after_trial(Role::Owner).await?;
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
