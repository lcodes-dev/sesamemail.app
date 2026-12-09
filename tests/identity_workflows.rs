use app::models::{DnsRecord, Identity, IdentityKind, IdentityStatus, RecordPurpose, RecordStatus, Workspace};
use app::services::aws::{FakeAws, MailFromStatus, SesGateway};
use app::testing::{fast_control_plane, sending_region};
use app::workflows::{VerifyIdentity, check_now};
use laravel::Application;
use laravel::model::{create, update};
use laravel::testing::prelude::*;

async fn identity(kind: IdentityKind, name: &str) -> laravel::Result<Identity> {
    fast_control_plane().await?;
    let workspace = Workspace::factory().create().await?;
    let region = sending_region(&workspace, "eu-west-1").await?;

    app::testing::identity(&region, kind, name).await
}

#[laravel::test]
async fn a_domain_verifies_once_its_records_are_published(app: Application) -> laravel::Result<()> {
    let domain = identity(IdentityKind::Domain, "acme.io").await?;

    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    run.assert_waiting_for(check_now(domain.id));

    let waiting = Identity::find_or_fail(domain.id).await?;
    assert_eq!(waiting.status, IdentityStatus::Verifying);
    assert_eq!(waiting.mail_from_domain.as_deref(), Some("mail.acme.io"));
    assert!(waiting.next_check_at.is_some());
    let records = domain.dns_records().get().await?;
    assert_eq!(records.len(), 6);
    let dkim: Vec<&DnsRecord> = records.iter().filter(|r| r.purpose == RecordPurpose::Dkim).collect();
    assert_eq!(dkim.len(), 3);
    assert!(dkim[0].value.ends_with(".dkim.amazonses.com"));
    assert!(records.iter().all(|record| record.status == RecordStatus::Pending));

    app.travel(61.seconds());
    run.advance().await.assert_completed();

    let verified = Identity::find_or_fail(domain.id).await?;
    assert_eq!(verified.status, IdentityStatus::Verified);
    assert_eq!(verified.mail_from_status, Some(MailFromStatus::Success));
    assert!(verified.verified_at.is_some());
    let records = domain.dns_records().get().await?;
    assert!(records.iter().all(|record| record.status == RecordStatus::Verified));

    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("ses:CreateEmailIdentity"), 1);
    assert_eq!(fake.calls_to("ses:PutEmailIdentityConfigurationSetAttributes"), 0);

    Ok(())
}

#[laravel::test]
async fn ses_is_only_asked_once_dns_looks_right(app: Application) -> laravel::Result<()> {
    let domain = identity(IdentityKind::Domain, "acme.io").await?;
    let token = check_now(domain.id);

    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("ses:GetEmailIdentity"), 1);

    run.resume(&token, ()).await.assert_waiting_for(&token);
    run.resume(&token, ()).await.assert_waiting_for(&token);
    assert_eq!(fake.calls_to("ses:GetEmailIdentity"), 1);

    // The fake DNS publishes the records once the fake identity is 20 s old...
    app.travel(21.seconds());
    run.resume(&token, ()).await.assert_completed();
    assert_eq!(fake.calls_to("ses:GetEmailIdentity"), 2);

    Ok(())
}

#[laravel::test]
async fn a_dkim_failure_in_ses_fails_the_identity_with_the_reason(app: Application) -> laravel::Result<()> {
    // The fake never publishes records for names containing `fail`...
    let domain = identity(IdentityKind::Domain, "fail.acme.io").await?;

    app.workflow(VerifyIdentity { identity_id: domain.id })
        .await
        .assert_failed();

    let failed = Identity::find_or_fail(domain.id).await?;
    assert_eq!(failed.status, IdentityStatus::Failed);
    assert!(failed.last_error.unwrap().contains("couldn't find the DNS records"));

    Ok(())
}

#[laravel::test]
async fn an_email_address_verifies_without_dns(app: Application) -> laravel::Result<()> {
    let email = identity(IdentityKind::Email, "hello@acme.io").await?;

    let run = app.workflow(VerifyIdentity { identity_id: email.id }).await;
    assert!(email.dns_records().get().await?.is_empty());
    assert_eq!(
        app.resolve::<FakeAws>()
            .await
            .calls_to("ses:PutEmailIdentityMailFromAttributes"),
        0
    );

    app.travel(61.seconds());
    run.advance().await.assert_completed();
    assert_eq!(Identity::find_or_fail(email.id).await?.status, IdentityStatus::Verified);

    Ok(())
}

#[laravel::test]
async fn an_imported_identity_is_read_but_never_changed(app: Application) -> laravel::Result<()> {
    let mut domain = identity(IdentityKind::Domain, "acme.io").await?;
    update!(domain { imported: true }).await?;
    let ses = app.resolve::<dyn SesGateway>().await;
    ses.create_email_identity(&domain.target(), "acme.io", None).await?;

    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    app.travel(61.seconds());
    run.advance().await.assert_completed();

    let fake = app.resolve::<FakeAws>().await;
    assert_eq!(fake.calls_to("ses:CreateEmailIdentity"), 1);
    assert_eq!(fake.calls_to("ses:PutEmailIdentityMailFromAttributes"), 0);
    assert_eq!(fake.calls_to("ses:PutEmailIdentityConfigurationSetAttributes"), 0);
    assert!(domain.dns_records().get().await?.is_empty());
    assert_eq!(
        Identity::find_or_fail(domain.id).await?.status,
        IdentityStatus::Verified
    );

    Ok(())
}

#[laravel::test]
async fn deleting_the_identity_ends_the_run(app: Application) -> laravel::Result<()> {
    let domain = identity(IdentityKind::Domain, "acme.io").await?;
    let token = check_now(domain.id);

    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    Identity::find_or_fail(domain.id).await?.delete().await?;

    run.resume(&token, ()).await.assert_completed();

    Ok(())
}

#[laravel::test]
async fn records_from_an_earlier_identity_are_dropped(app: Application) -> laravel::Result<()> {
    let domain = identity(IdentityKind::Domain, "acme.io").await?;
    create!(DnsRecord {
        identity_id: domain.id,
        purpose: RecordPurpose::Dkim,
        record_type: app::models::RecordType::Cname,
        host: "stale._domainkey.acme.io",
        value: "stale.dkim.amazonses.com",
        status: RecordStatus::Pending,
    })
    .await?;

    app.workflow(VerifyIdentity { identity_id: domain.id }).await;

    let records = domain.dns_records().get().await?;
    assert_eq!(records.len(), 6);
    assert!(records.iter().all(|record| !record.host.starts_with("stale.")));

    Ok(())
}

struct BrokenDns;

#[async_trait::async_trait]
impl app::services::dns::Dns for BrokenDns {
    async fn lookup(&self, _: app::models::RecordType, _: &str) -> laravel::Result<Vec<String>> {
        Err(laravel::Error::msg("SERVFAIL"))
    }
}

#[laravel::test]
async fn resolver_errors_count_as_missing_records(app: Application) -> laravel::Result<()> {
    app.swap_as(std::sync::Arc::new(BrokenDns) as std::sync::Arc<dyn app::services::dns::Dns>);
    let domain = identity(IdentityKind::Domain, "acme.io").await?;
    let token = check_now(domain.id);

    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    run.resume(&token, ()).await.assert_waiting_for(&token);

    assert_eq!(
        Identity::find_or_fail(domain.id).await?.status,
        IdentityStatus::Verifying
    );

    Ok(())
}
