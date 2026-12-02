use app::models::{ActorType, Audit, AuditLog, PolicyParameter, User};
use laravel::Application;
use laravel::testing::prelude::*;

#[cfg(feature = "saas")]
fn saas_app() -> Application {
    app::testing::configure().with_env("SAAS_ENABLED", "true").create()
}

#[laravel::test]
async fn seeded_parameters_are_typed(_app: Application) -> laravel::Result<()> {
    assert_eq!(PolicyParameter::current::<u32>("send.max_recipients").await?, 50);
    assert_eq!(
        PolicyParameter::current::<f64>("guardrail.bounce_rate_pause").await?,
        0.05
    );
    assert_eq!(
        PolicyParameter::current::<String>("tenant.reputation_policy").await?,
        "standard"
    );

    Ok(())
}

#[laravel::test]
async fn unknown_parameters_are_an_error(_app: Application) {
    assert!(PolicyParameter::current::<u32>("send.nope").await.is_err());
}

#[laravel::test]
async fn private_webhook_targets_are_allowed_when_self_hosting(_app: Application) -> laravel::Result<()> {
    assert!(PolicyParameter::current::<bool>("webhooks.allow_private_targets").await?);

    Ok(())
}

#[cfg(feature = "saas")]
#[laravel::test(app = saas_app)]
async fn private_webhook_targets_are_refused_with_saas(_app: Application) -> laravel::Result<()> {
    assert!(!PolicyParameter::current::<bool>("webhooks.allow_private_targets").await?);

    Ok(())
}

#[laravel::test]
async fn audit_entries_redact_secrets(_app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;

    let entry = Audit {
        target: Some(("user", user.id.to_string())),
        summary: json!({
            "email": "a@example.com",
            "password": "hunter2",
            "nested": [{ "secret_access_key": "abc" }],
        }),
        ..Audit::new((ActorType::User, Some(user.id)), "user.updated")
    }
    .record()
    .await?;

    let stored = AuditLog::find_or_fail(entry.id).await?;
    assert_eq!(stored.action, "user.updated");
    assert_eq!(
        stored.summary,
        json!({
            "email": "a@example.com",
            "password": "[redacted]",
            "nested": [{ "secret_access_key": "[redacted]" }],
        })
    );

    Ok(())
}
