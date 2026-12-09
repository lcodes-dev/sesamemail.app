use app::http::handlers::{campaigns, contact_lists, inboxes, subscription, templates};
use app::models::{ApiKey, BillingSubscription, Interval, Plan, Role, SubscriptionStatus, User, Workspace};
use app::testing::member;
use laravel::Application;
use laravel::http::client;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use serde_json::{Value, json};

fn billed_app() -> Application {
    app::testing::configure()
        .with_envs([
            ("BILLING", "creem"),
            ("CREEM_API_KEY", "creem_test_key"),
            ("CREEM_PRODUCTS", "send_monthly=prod_send,engage_monthly=prod_engage"),
        ])
        .create()
}

/// An owner's workspace past its trial, on the plan given.
async fn on_plan(plan: Plan) -> laravel::Result<(User, Workspace)> {
    let (owner, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        trial_ends_at: Some(laravel::now().timestamp() - 1.hours())
    })
    .await?;
    create!(BillingSubscription {
        workspace_id: workspace.id,
        plan: plan,
        interval: Interval::Monthly,
        status: SubscriptionStatus::Active,
        creem_subscription_id: Some(format!("sub_{}", workspace.id)),
        product_id: "prod_send",
        current_period_end: Some(laravel::now().timestamp() + 240.hours()),
    })
    .await?;

    Ok((owner, workspace))
}

#[laravel::test(app = billed_app)]
async fn send_alone_locks_lists_and_campaigns_but_not_templates(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = on_plan(Plan::Send).await?;

    for page in [
        route!(campaigns::index, &workspace)?,
        route!(contact_lists::index, &workspace)?,
    ] {
        app.get(page)
            .acting_as(&owner)
            .await
            .assert_ok()
            .assert_inertia()
            .component("PlanRequired")
            .equals("feature", "marketing")
            .equals("workspace.locked", json!(["marketing", "mailboxes"]));
    }
    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "name": "News" }))
        .await
        .assert_inertia()
        .component("PlanRequired");
    app.get(route!(templates::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("templates/Index");

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn marketing_plans_and_the_trial_open_campaigns(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = on_plan(Plan::SendMarketing).await?;
    let (trialing, trial_workspace) = member(Role::Owner).await?;

    app.get(route!(campaigns::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("campaigns/Index")
        .equals("workspace.locked", json!(["mailboxes"]));
    app.get(route!(campaigns::index, &trial_workspace)?)
        .acting_as(&trialing)
        .await
        .assert_inertia()
        .component("campaigns/Index")
        .equals("workspace.locked", json!([]));

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn the_api_answers_lists_with_plan_required(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = on_plan(Plan::Send).await?;
    let (_, key) = ApiKey::issue(&workspace, "App", &owner).await?;
    let (engaged, engaged_workspace) = on_plan(Plan::Engage).await?;
    let (_, engaged_key) = ApiKey::issue(&engaged_workspace, "App", &engaged).await?;

    app.get("/v1/lists")
        .token(&key)
        .await
        .assert_status(402)
        .assert_json_path("error.code", "plan_required");
    app.get("/v1/lists").token(&engaged_key).await.assert_ok();

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn a_downgrade_keeps_marketing_until_the_period_ends(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = on_plan(Plan::Engage).await?;
    let _creem = client::fake().with(
        &format!("api.creem.io/v1/subscriptions/sub_{}/upgrade", workspace.id),
        json!({ "id": "sub_1" }),
    );

    app.put(route!(subscription::update, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "plan": "send", "interval": "monthly" }))
        .await
        .assert_redirect();

    let current = BillingSubscription::of(&workspace).await?.unwrap();
    assert_eq!((current.plan, current.previous_plan), (Plan::Send, Some(Plan::Engage)));
    app.get(route!(campaigns::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("campaigns/Index");

    app.travel(11.days());
    app.get(route!(campaigns::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("PlanRequired")
        .equals("billing.subscription.plan", Value::from("send"));

    Ok(())
}

#[laravel::test(app = billed_app)]
async fn inboxes_need_the_inbox_add_on(app: Application) -> laravel::Result<()> {
    let (owner, workspace) = on_plan(Plan::Send).await?;
    app.get(route!(inboxes::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("PlanRequired")
        .equals("feature", "mailboxes");

    let (owner, workspace) = on_plan(Plan::SendInbox).await?;
    app.get(route!(inboxes::index, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .component("inboxes/Index");

    Ok(())
}
