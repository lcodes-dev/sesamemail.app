use app::http::handlers::{developers, settings};
use app::models::{ApiKey, Membership, Role, User, Webhook, Workspace};
use app::testing::{member, sending_region};
use laravel::db;
use laravel::http::client;
use laravel::model::create;
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

#[laravel::test]
async fn keys_direct_sending_and_webhooks_share_one_page(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let _http = client::fake().with("hooks.acme.io/*", 502);
    let (user, workspace) = member(Role::Developer).await?;
    sending_region(&workspace, "eu-west-1").await?;
    ApiKey::issue(&workspace, "Production app", &user).await?;
    let endpoint = create!(Webhook {
        workspace_id: workspace.id,
        url: "https://hooks.acme.io/events",
        event_types: db::Json(vec!["delivery".to_string()]),
        enabled: true,
    })
    .await?;
    let delivery = app::webhooks::queue(&workspace, &endpoint, "delivery", None, json!({})).await?;
    app.job(app::jobs::DeliverWebhook {
        delivery_id: delivery.id,
    })
    .await
    .assert_failed();

    app.get(route!(developers::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("developers/Show")
        .equals("keys.0.name", "Production app")
        .equals("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com")
        .equals("regions.0.configuration_set", format!("sesame-{}", workspace.slug))
        .equals("webhooks.0.waiting", 1)
        .equals("webhooks.0.last_code", 502)
        .equals("workspace.failing_webhooks", 1)
        .equals("can_manage", true);

    Ok(())
}

#[laravel::test]
async fn tenant_workspaces_have_no_direct_sending(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().tenant().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(developers::show, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("regions", 0);

    Ok(())
}

#[laravel::test]
async fn the_old_pages_redirect(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let base = format!("/w/{}", workspace.slug);

    for old in ["api-keys", "direct-sending"] {
        app.get(format!("{base}/{old}"))
            .acting_as(&user)
            .await
            .assert_redirect_to(route!(developers::show, &workspace)?);
    }
    app.get(format!("{base}/regions"))
        .acting_as(&user)
        .await
        .assert_redirect_to(route!(settings::aws::show, &workspace)?);

    Ok(())
}
