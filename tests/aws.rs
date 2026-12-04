use std::time::Duration;

use app::services::aws::{
    DkimStatus, EventQueue, FakeAws, OutgoingEmail, SendOutcome, SesGateway, Target, TenantResource, TenantSending,
};
use laravel::Application;
use laravel::str;
use laravel::testing::prelude::*;
use serde_json::Value;

/// Each call gets its own connection, so its own control-plane bucket.
fn target(region: &str) -> Target {
    Target {
        connection: str::uuid7(),
        region: region.to_owned(),
    }
}

fn email(to: &str) -> OutgoingEmail {
    OutgoingEmail {
        from: "hello@acme.io".to_owned(),
        to: vec![to.to_owned()],
        subject: "Hi".to_owned(),
        text: Some("Hello".to_owned()),
        configuration_set: "sesame-acme".to_owned(),
        ..OutgoingEmail::default()
    }
}

fn event_types(messages: &[app::services::aws::QueueMessage]) -> Vec<String> {
    messages
        .iter()
        .map(|message| {
            let envelope: Value = serde_json::from_str(&message.body).unwrap();
            let event: Value = serde_json::from_str(envelope["Message"].as_str().unwrap()).unwrap();
            event["eventType"].as_str().unwrap().to_owned()
        })
        .collect()
}

#[laravel::test]
async fn sends_publish_events_to_the_region_queue(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;
    let queue = app.resolve::<dyn EventQueue>().await;
    let eu = target("eu-west-1");

    let mut message = email("someone@example.com");
    message.cc = vec!["bounce@example.com".to_owned()];
    let outcome = ses.send_email(&eu, &message).await;
    assert!(matches!(outcome, SendOutcome::Accepted { .. }));

    let received = queue.receive(&eu, "queue", 10, Duration::from_secs(10)).await?;
    assert_eq!(event_types(&received), ["Send", "Delivery", "Bounce"]);
    assert!(
        queue
            .receive(&target("us-east-1"), "queue", 10, Duration::ZERO)
            .await?
            .is_empty()
    );

    Ok(())
}

#[laravel::test]
async fn undeleted_messages_come_back_after_the_visibility_timeout(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;
    let queue = app.resolve::<dyn EventQueue>().await;
    let eu = target("eu-west-1");
    ses.send_email(&eu, &email("someone@example.com")).await;

    let first = queue.receive(&eu, "queue", 10, Duration::ZERO).await?;
    queue.delete(&eu, "queue", &[first[0].receipt_handle.clone()]).await?;
    assert!(queue.receive(&eu, "queue", 10, Duration::ZERO).await?.is_empty());

    app.travel(61.seconds());

    let again = queue.receive(&eu, "queue", 10, Duration::ZERO).await?;
    assert_eq!(event_types(&again), ["Delivery"]);
    assert_ne!(again[0].receipt_handle, first[1].receipt_handle);

    Ok(())
}

#[laravel::test]
async fn special_recipients_choose_the_send_outcome(app: Application) {
    let ses = app.resolve::<dyn SesGateway>().await;
    let fake = app.resolve::<FakeAws>().await;
    let eu = target("eu-west-1");

    assert_eq!(
        ses.send_email(&eu, &email("a+timeout@example.com")).await,
        SendOutcome::TimedOut
    );
    assert_eq!(
        ses.send_email(&eu, &email("a+throttle@example.com")).await,
        SendOutcome::Throttled
    );
    assert!(matches!(
        ses.send_email(&eu, &email("a+reject@example.com")).await,
        SendOutcome::Rejected { .. }
    ));
    assert_eq!(fake.calls_to("ses:SendEmail"), 3);
}

#[laravel::test]
async fn identities_verify_after_twenty_seconds(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;
    let eu = || target("eu-west-1");

    let created = ses.create_email_identity(&eu(), "Acme.io", None).await?;
    assert!(!created.verified);
    assert_eq!(created.dkim_tokens.len(), 3);
    ses.create_email_identity(&eu(), "fail.acme.io", None).await?;

    app.travel(21.seconds());

    let identity = ses.email_identity(&eu(), "acme.io").await?.unwrap();
    assert!(identity.verified);
    assert_eq!(identity.dkim_tokens, created.dkim_tokens);
    let failing = ses.email_identity(&eu(), "fail.acme.io").await?.unwrap();
    assert_eq!(failing.dkim_status, DkimStatus::Failed);
    assert!(ses.email_identity(&target("us-east-1"), "acme.io").await?.is_none());

    Ok(())
}

#[laravel::test]
async fn only_the_home_region_has_production_access(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;

    assert!(ses.account(&target("eu-west-1")).await?.production_access);
    let sandbox = ses.account(&target("us-east-1")).await?;
    assert!(!sandbox.production_access);
    assert_eq!(sandbox.max_24h, 200.0);

    Ok(())
}

fn production_app() -> Application {
    app::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([("APP_ENV", "production"), ("AWS_DRIVER", "fake")])
        .create()
}

#[laravel::test(app = production_app)]
async fn the_fake_is_refused_in_production(_app: Application) {
    assert!(laravel::resolve::<dyn SesGateway>().await.is_err());
}

#[laravel::test]
async fn tenant_sends_need_the_tenant_enabled_and_its_resources_associated(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;
    let eu = target("eu-west-1");
    let mut message = email("someone@example.com");
    message.tenant = Some("sesame-acme".to_owned());

    let refused = |outcome: SendOutcome| matches!(outcome, SendOutcome::Rejected { .. });
    assert!(refused(ses.send_email(&eu, &message).await));

    let arn = ses.create_tenant(&eu, "sesame-acme").await?;
    ses.associate_with_tenant(
        &eu,
        "sesame-acme",
        &TenantResource::ConfigurationSet("sesame-acme".into()),
    )
    .await?;
    assert!(refused(ses.send_email(&eu, &message).await));

    ses.associate_with_tenant(&eu, "sesame-acme", &TenantResource::Identity("acme.io".into()))
        .await?;
    assert!(matches!(
        ses.send_email(&eu, &message).await,
        SendOutcome::Accepted { .. }
    ));

    ses.set_tenant_sending(&eu, &arn, TenantSending::Disabled).await?;
    assert!(refused(ses.send_email(&eu, &message).await));
    assert!(!ses.tenant_status(&eu, &arn).await?.sending());

    Ok(())
}

#[laravel::test]
async fn tenant_bounces_stay_off_the_account_suppression_list(app: Application) -> laravel::Result<()> {
    let ses = app.resolve::<dyn SesGateway>().await;
    let eu = target("eu-west-1");
    ses.create_tenant(&eu, "sesame-acme").await?;
    for resource in [
        TenantResource::ConfigurationSet("sesame-acme".into()),
        TenantResource::Identity("acme.io".into()),
    ] {
        ses.associate_with_tenant(&eu, "sesame-acme", &resource).await?;
    }

    let mut message = email("bounce@example.com");
    message.tenant = Some("sesame-acme".to_owned());
    ses.send_email(&eu, &message).await;

    assert!(ses.account_suppressions(&eu).await?.is_empty());

    Ok(())
}
