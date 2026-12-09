use app::http::handlers::identities;
use app::models::{
    DnsRecord, Identity, IdentityKind, IdentityStatus, RecordPurpose, RecordStatus, RecordType, Role, Sender, User,
    WiringStatus, Workspace,
};
use app::services::aws::{FakeAws, SesGateway, Target};
use app::testing::fast_control_plane;
use app::workflows::{VerifyIdentity, check_now};
use laravel::Application;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

async fn member(role: Role) -> laravel::Result<(User, Workspace)> {
    let (user, workspace) = app::testing::member(role).await?;
    app::testing::sending_region(&workspace, "eu-west-1").await?;

    Ok((user, workspace))
}

async fn added(workspace: &Workspace, name: &str, status: IdentityStatus) -> laravel::Result<Identity> {
    let region = workspace.regions().first_or_fail().await?;
    let mut identity = app::testing::identity(&region, IdentityKind::Domain, name).await?;
    update!(identity { status: status }).await?;

    Ok(identity)
}

#[laravel::test]
async fn developers_add_domains(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Acme.IO.", "region": "eu-west-1" }))
        .await
        .assert_redirect();

    let identity = workspace.identities().first().await?.unwrap();
    assert_eq!(identity.name, "acme.io");
    assert_eq!(identity.kind, IdentityKind::Domain);
    assert_eq!(identity.status, IdentityStatus::Pending);
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == identity.id);

    Ok(())
}

#[laravel::test]
async fn campaign_managers_cannot_add_domains(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "acme.io", "region": "eu-west-1" }))
        .await
        .assert_forbidden();

    app.get(route!(identities::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .equals("can_manage", false);

    Ok(())
}

#[laravel::test]
async fn identities_need_a_region_that_has_finished_setting_up(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let mut region = workspace.regions().first().await?.unwrap();
    update!(region {
        wiring_status: WiringStatus::Pending
    })
    .await?;

    for form in [
        json!({ "name": "acme.io", "region": "eu-west-1" }),
        json!({ "name": "acme.io", "region": "us-east-1" }),
    ] {
        app.post(route!(identities::store, &workspace)?)
            .acting_as(&user)
            .json(form)
            .await
            .assert_unprocessable()
            .assert_invalid(&["region"]);
    }

    Ok(())
}

#[laravel::test]
async fn a_domain_is_added_once_per_region(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    added(&workspace, "acme.io", IdentityStatus::Verified).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "acme.io", "region": "eu-west-1" }))
        .await
        .assert_unprocessable()
        .assert_invalid(&["name"]);

    Ok(())
}

#[laravel::test]
async fn senders_must_be_domains_or_addresses(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    for name in ["not a domain", "acme", "-acme.io", "hello@acme", "a b@acme.io"] {
        app.post(route!(identities::store, &workspace)?)
            .acting_as(&user)
            .json(json!({ "name": name, "region": "eu-west-1" }))
            .await
            .assert_unprocessable()
            .assert_invalid(&["name"]);
    }

    Ok(())
}

#[laravel::test]
async fn the_detail_page_lists_records_and_senders(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Verifying).await?;
    create!(DnsRecord {
        identity_id: domain.id,
        purpose: RecordPurpose::MailFromMx,
        record_type: RecordType::Mx,
        host: "mail.acme.io",
        value: "feedback-smtp.eu-west-1.amazonses.com",
        priority: Some(10),
        status: RecordStatus::Pending,
    })
    .await?;
    create!(Sender {
        workspace_id: workspace.id,
        identity_id: domain.id,
        local_part: "hello",
    })
    .await?;

    app.get(route!(identities::show, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("identities/Show")
        .equals("identity.status", "verifying")
        .equals("configuration_set", format!("sesame-{}", workspace.slug))
        .first("records", |record| {
            record
                .equals("record_type", "MX")
                .equals("priority", 10)
                .equals("status", "pending")
                .etc()
        })
        .first("senders", |sender| sender.equals("local_part", "hello").etc());

    app.get(route!(identities::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("identities/Index")
        .equals("regions", json!([{ "region": "eu-west-1", "production": true }]))
        .first("identities", |row| {
            row.equals("name", "acme.io").equals("senders_count", 1).etc()
        });

    Ok(())
}

#[laravel::test]
async fn other_workspaces_domains_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let other = Workspace::factory().create().await?;
    app::testing::sending_region(&other, "eu-west-1").await?;
    let theirs = added(&other, "theirs.io", IdentityStatus::Verified).await?;

    app.get(route!(identities::show, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();
    app.delete(route!(identities::destroy, &workspace, &theirs)?)
        .acting_as(&user)
        .await
        .assert_not_found();
    app.post(route!(identities::senders::store, &workspace, &theirs)?)
        .acting_as(&user)
        .json(json!({ "local_part": "hello" }))
        .await
        .assert_not_found();

    assert!(Identity::find(theirs.id).await?.is_some());

    Ok(())
}

#[laravel::test]
async fn senders_are_added_once(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Verified).await?;

    app.post(route!(identities::senders::store, &workspace, &domain)?)
        .acting_as(&user)
        .json(json!({ "local_part": "Support", "reply_to": "help@acme.io" }))
        .await
        .assert_redirect();
    app.post(route!(identities::senders::store, &workspace, &domain)?)
        .acting_as(&user)
        .json(json!({ "local_part": "support" }))
        .await
        .assert_unprocessable()
        .assert_invalid(&["local_part"]);

    let senders = domain.senders().get().await?;
    assert_eq!(senders.len(), 1);
    assert_eq!(senders[0].local_part, "support");
    assert_eq!(senders[0].reply_to.as_deref(), Some("help@acme.io"));

    app.delete(route!(identities::senders::destroy, &workspace, &domain, &senders[0])?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(domain.senders().get().await?.is_empty());

    Ok(())
}

#[laravel::test]
async fn checking_a_failed_domain_starts_over(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;
    let mut domain = added(&workspace, "acme.io", IdentityStatus::Failed).await?;
    update!(domain {
        last_error: Some("the DNS records weren't found in time"),
        check_attempts: 40,
    })
    .await?;

    app.post(route!(identities::dns_checks::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    let domain = Identity::find_or_fail(domain.id).await?;
    assert_eq!(domain.status, IdentityStatus::Pending);
    assert!(domain.last_error.is_none());
    assert_eq!(domain.check_attempts, 0);
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == domain.id);

    Ok(())
}

#[laravel::test]
async fn deleting_a_domain_removes_it_from_ses(app: Application) -> laravel::Result<()> {
    app::testing::fast_control_plane().await?;
    let (user, workspace) = member(Role::Admin).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Verified).await?;

    app.delete(route!(identities::destroy, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    assert!(Identity::find(domain.id).await?.is_none());
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:DeleteEmailIdentity"), 1);

    Ok(())
}

#[laravel::test]
async fn a_domain_already_in_ses_is_imported_and_left_there(app: Application) -> laravel::Result<()> {
    app::testing::fast_control_plane().await?;
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Admin).await?;
    let region = workspace.regions().first_or_fail().await?;
    let target = Target {
        connection: region.aws_connection_id,
        region: "eu-west-1".to_owned(),
    };
    let ses = app.resolve::<dyn SesGateway>().await;
    ses.create_email_identity(&target, "acme.io", None).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "acme.io", "region": "eu-west-1" }))
        .await
        .assert_redirect();
    let domain = workspace.identities().first_or_fail().await?;
    assert!(domain.imported);
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == domain.id);

    app.delete(route!(identities::destroy, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    assert!(Identity::find(domain.id).await?.is_none());
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:DeleteEmailIdentity"), 0);
    assert!(ses.email_identity(&target, "acme.io").await?.is_some());

    Ok(())
}

#[laravel::test]
async fn identities_already_in_ses_can_be_imported(app: Application) -> laravel::Result<()> {
    app::testing::fast_control_plane().await?;
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Admin).await?;
    let region = workspace.regions().first_or_fail().await?;
    let target = Target {
        connection: region.aws_connection_id,
        region: "eu-west-1".to_owned(),
    };
    let ses = app.resolve::<dyn SesGateway>().await;
    ses.create_email_identity(&target, "acme.io", None).await?;
    ses.create_email_identity(&target, "hello@example.com", None).await?;
    added(&workspace, "example.com", IdentityStatus::Verified).await?;
    ses.create_email_identity(&target, "example.com", None).await?;

    app.get("/w/".to_owned() + &workspace.slug + "/identity-imports")
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("regions.0.region", "eu-west-1")
        .satisfies("regions.0.identities", |identities: Vec<serde_json::Value>| {
            let names: Vec<&str> = identities
                .iter()
                .filter_map(|identity| identity["name"].as_str())
                .collect();
            names == ["acme.io", "hello@example.com"]
        });

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "hello@example.com", "region": "eu-west-1" }))
        .await
        .assert_redirect();
    let imported = Identity::first_where(Identity::name.eq("hello@example.com"))
        .await?
        .unwrap();
    assert!(imported.imported);
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == imported.id);

    Ok(())
}

#[laravel::test]
async fn campaign_managers_cannot_import(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;

    app.get("/w/".to_owned() + &workspace.slug + "/identity-imports")
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn single_addresses_can_be_verified(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Developer).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "Founder@Gmail.com", "region": "eu-west-1" }))
        .await
        .assert_redirect();

    let identity = workspace.identities().first().await?.unwrap();
    assert_eq!(identity.kind, IdentityKind::Email);
    assert_eq!(identity.name, "founder@gmail.com");
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == identity.id);

    Ok(())
}

#[laravel::test]
async fn checking_restarts_a_run_that_was_lost(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Verifying).await?;

    app.post(route!(identities::dns_checks::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == domain.id);

    Ok(())
}

#[laravel::test]
async fn internationalized_domains_can_be_added(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;

    app.post(route!(identities::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "example.xn--p1ai", "region": "eu-west-1" }))
        .await
        .assert_redirect();

    assert_eq!(workspace.identities().first_or_fail().await?.name, "example.xn--p1ai");

    Ok(())
}

#[laravel::test]
async fn email_addresses_have_no_senders(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = workspace.regions().first_or_fail().await?;
    let address = app::testing::identity(&region, IdentityKind::Email, "founder@acme.io").await?;

    app.post(route!(identities::senders::store, &workspace, &address)?)
        .acting_as(&user)
        .json(json!({ "local_part": "support" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn checking_a_running_verification_wakes_it_up(app: Application) -> laravel::Result<()> {
    fast_control_plane().await?;
    let (user, workspace) = member(Role::Owner).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Pending).await?;
    let run = app.workflow(VerifyIdentity { identity_id: domain.id }).await;
    run.assert_waiting_for(check_now(domain.id));

    app.post(route!(identities::dns_checks::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:CreateEmailIdentity"), 1);

    Ok(())
}

#[laravel::test]
async fn members_send_a_test_to_themselves(app: Application) -> laravel::Result<()> {
    let _queue = laravel::queue::fake();
    let (user, workspace) = member(Role::Developer).await?;
    let domain = added(&workspace, "acme.io", IdentityStatus::Verified).await?;

    app.post(route!(identities::test_sends::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    let message = workspace.messages().first_or_fail().await?;
    assert_eq!(message.source, app::models::Source::Test);
    assert_eq!(message.from_address, "test@acme.io");
    assert_eq!(message.recipients_preview, user.email);

    Ok(())
}

#[laravel::test]
async fn a_pending_address_gets_a_fresh_verification_email(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Developer).await?;
    let region = workspace.regions().first_or_fail().await?;
    let address = app::testing::identity(&region, IdentityKind::Email, "me@solo.dev").await?;

    app.post(route!(identities::resends::store, &workspace, &address)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:DeleteEmailIdentity"), 1);
    workflows.assert_started_where::<VerifyIdentity>(|run| run.identity_id == address.id);

    Ok(())
}
