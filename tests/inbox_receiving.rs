use app::http::handlers::{identities, inboxes};
use app::models::{
    Contact, Conversation, ConversationMessage, ConversationStatus, DnsRecord, Identity, IdentityKind, IdentityStatus,
    Inbox, RecordPurpose, RecordStatus, Role, Sender, WiringStatus, Workspace,
};
use app::services::aws::FakeAws;
use app::testing::{member, verified_domain};
use app::workflows::{EnableReceiving, VerifyIdentity, rule_name};
use laravel::Application;
use laravel::db;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

async fn receiving(app: &Application, workspace: &Workspace) -> laravel::Result<Inbox> {
    let domain = verified_domain(workspace, "acme.io").await?;
    let region = domain.connection_region().first_or_fail().await?;
    let mut sub_domain = app::testing::identity(&region, IdentityKind::Domain, "in.acme.io").await?;
    update!(sub_domain {
        receiving: true,
        status: IdentityStatus::Verified,
    })
    .await?;
    app.workflow(EnableReceiving {
        identity_id: sub_domain.id,
    })
    .await
    .assert_completed();

    create!(Inbox {
        workspace_id: workspace.id,
        identity_id: domain.id,
        name: "Support",
        local_part: "support",
        forwarded: true,
    })
    .await
}

fn email(from: &str, subject: &str, extra_headers: &str) -> String {
    format!(
        "From: Jane Doe <{from}>\r\nTo: support@acme.io\r\nSubject: {subject}\r\nMessage-ID: <{subject}@example.com>\r\n{extra_headers}Content-Type: text/plain\r\n\r\nHello there\r\n"
    )
}

async fn drops(reason: &str) -> laravel::Result<Option<i64>> {
    db::query!("SELECT count FROM ingest_drops WHERE reason = {reason}")
        .scalar::<i64>()
        .await
}

#[laravel::test]
async fn owners_set_up_receiving_for_a_verified_domain(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;
    let domain = verified_domain(&workspace, "acme.io").await?;

    app.post(route!(identities::receiving::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_redirect();

    let sub_domain = Identity::first_where(Identity::name.eq("in.acme.io")).await?.unwrap();
    assert!(sub_domain.receiving);
    workflows.assert_started::<VerifyIdentity>();
    workflows.assert_started::<EnableReceiving>();

    Ok(())
}

#[laravel::test]
async fn only_verified_domains_receive_email(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let mut domain = verified_domain(&workspace, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verifying
    })
    .await?;

    app.post(route!(identities::receiving::store, &workspace, &domain)?)
        .acting_as(&user)
        .await
        .assert_invalid(&["identity"]);

    Ok(())
}

#[laravel::test]
async fn enabling_receiving_wires_the_region_and_adds_a_rule(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    receiving(&app, &workspace).await?;

    let region = workspace.regions().first_or_fail().await?;
    assert_eq!(region.receiving_status, Some(WiringStatus::Ready));
    assert_eq!(region.inbound_rule_set.as_deref(), Some("sesame"));
    let sub_domain = Identity::first_where(Identity::name.eq("in.acme.io")).await?.unwrap();
    let rule = app
        .resolve::<FakeAws>()
        .await
        .receipt_rule("eu-west-1", &rule_name(&sub_domain))
        .unwrap();
    assert_eq!(rule.recipients, vec!["in.acme.io".to_owned()]);
    assert_eq!(rule.prefix, format!("{}/", workspace.id));

    Ok(())
}

#[laravel::test]
async fn an_accounts_own_active_rule_set_is_kept(app: Application) -> laravel::Result<()> {
    app.resolve::<FakeAws>()
        .await
        .with_active_rule_set("eu-west-1", "existing");
    let (_, workspace) = member(Role::Owner).await?;
    receiving(&app, &workspace).await?;

    let region = workspace.regions().first_or_fail().await?;
    assert_eq!(region.inbound_rule_set.as_deref(), Some("existing"));

    Ok(())
}

#[laravel::test]
async fn received_email_opens_a_conversation(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let inbox = receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;

    assert!(fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("Jane@Example.com", "Help", "")
    ));
    app.tick("ses.inbound").await?;

    let conversation = Conversation::first_where(Conversation::inbox_id.eq(inbox.id))
        .await?
        .unwrap();
    assert_eq!(conversation.number, 1);
    assert_eq!(conversation.subject, "Help");
    assert_eq!(conversation.status, ConversationStatus::Open);
    assert_eq!(conversation.customer_email, "jane@example.com");
    let contact = Contact::find_or_fail(conversation.contact_id.unwrap()).await?;
    assert_eq!(contact.name.as_deref(), Some("Jane Doe"));
    let message = ConversationMessage::first_where(ConversationMessage::conversation_id.eq(conversation.id))
        .await?
        .unwrap();
    assert_eq!(message.text.trim(), "Hello there");
    assert!(!message.verdicts.spam);
    assert!(Inbox::find_or_fail(inbox.id).await?.last_email_at.is_some());

    Ok(())
}

#[laravel::test]
async fn replies_join_their_conversation_and_reopen_it(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;
    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("jane@example.com", "Help", ""),
    );
    app.tick("ses.inbound").await?;
    let mut conversation = Conversation::query().first_or_fail().await?;
    update!(conversation {
        status: ConversationStatus::Closed
    })
    .await?;

    fake.receive_email(
        "eu-west-1",
        "support+c1@in.acme.io",
        &email("jane@example.com", "Re", ""),
    );
    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("jane@example.com", "Again", "In-Reply-To: <Help@example.com>\r\n"),
    );
    app.tick("ses.inbound").await?;

    assert_eq!(Conversation::query().count().await?, 1);
    assert_eq!(ConversationMessage::query().count().await?, 3);
    let reopened = Conversation::find_or_fail(conversation.id).await?;
    assert_eq!(reopened.status, ConversationStatus::Open);

    Ok(())
}

#[laravel::test]
async fn spam_is_kept_apart_and_viruses_are_dropped(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;

    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("a@example.com", "Spam", "X-Fake-Spam: yes\r\n"),
    );
    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("b@example.com", "Virus", "X-Fake-Virus: yes\r\n"),
    );
    fake.receive_email("eu-west-1", "nobody@in.acme.io", &email("c@example.com", "Lost", ""));
    app.tick("ses.inbound").await?;

    let spam = Conversation::query().first_or_fail().await?;
    assert_eq!(spam.status, ConversationStatus::Spam);
    assert_eq!(Conversation::query().count().await?, 1);
    assert_eq!(drops("inbound_virus").await?, Some(1));
    assert_eq!(drops("inbound_unknown_address").await?, Some(1));

    Ok(())
}

#[laravel::test]
async fn a_forwarding_confirmation_is_captured_for_the_owner(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let inbox = receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;
    let confirmation = "From: Gmail Team <forwarding-noreply@google.com>\r\nTo: support@in.acme.io\r\nSubject: (#482913771) Gmail Forwarding Confirmation\r\nContent-Type: text/plain\r\n\r\nTo allow forwarding, click https://mail.google.com/mail/vf-abc\r\n";

    fake.receive_email("eu-west-1", "support@in.acme.io", confirmation);
    app.tick("ses.inbound").await?;

    let inbox = Inbox::find_or_fail(inbox.id).await?;
    assert_eq!(inbox.forward_code.as_deref(), Some("482913771"));
    assert_eq!(
        inbox.forward_link.as_deref(),
        Some("https://mail.google.com/mail/vf-abc")
    );
    assert_eq!(Conversation::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn addresses_show_what_sends_and_what_receives(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = receiving(&app, &workspace).await?;
    let domain = Identity::first_where(Identity::name.eq("acme.io")).await?.unwrap();
    create!(Sender {
        workspace_id: workspace.id,
        identity_id: domain.id,
        local_part: "billing",
    })
    .await?;

    app.get(route!(identities::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("identities/Index")
        .has_count("identities", 1)
        .equals(&format!("receiving.{}.name", domain.id), "in.acme.io")
        .equals(&format!("receiving.{}.status", domain.id), "verified")
        .equals(
            "addresses",
            json!([
                {
                    "address": "support@acme.io",
                    "identity_id": domain.id,
                    "kind": "domain",
                    "status": "verified",
                    "imported": false,
                    "sent": null,
                    "inbox": { "id": inbox.id, "name": "Support", "forwards_to": "support@in.acme.io" },
                },
                {
                    "address": "billing@acme.io",
                    "identity_id": domain.id,
                    "kind": "domain",
                    "status": "verified",
                    "imported": false,
                    "sent": null,
                    "inbox": null,
                },
            ]),
        );

    Ok(())
}

#[laravel::test]
async fn a_new_conversation_gets_one_automatic_reply_an_hour_and_robots_none(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let mut inbox = receiving(&app, &workspace).await?;
    update!(inbox {
        auto_reply: true,
        auto_reply_text: Some("Thanks, we got it. Your ticket is #{{conversation.number}}.".to_owned()),
    })
    .await?;
    let fake = app.resolve::<FakeAws>().await;

    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("jane@example.com", "Help", ""),
    );
    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("jane@example.com", "Away", "Auto-Submitted: auto-replied\r\n"),
    );
    app.tick("ses.inbound").await?;
    fake.receive_email(
        "eu-west-1",
        "support@in.acme.io",
        &email("jane@example.com", "Another", ""),
    );
    app.tick("ses.inbound").await?;

    let sent = fake.sent();
    assert_eq!(sent.len(), 1);
    assert_eq!(sent[0].text.as_deref(), Some("Thanks, we got it. Your ticket is #1."));
    assert!(
        sent[0]
            .headers
            .contains(&("Auto-Submitted".to_owned(), "auto-replied".to_owned()))
    );
    let first = Conversation::first_where(Conversation::number.eq(1)).await?.unwrap();
    assert_eq!(first.status, ConversationStatus::Open, "the team still owes an answer");

    Ok(())
}

#[laravel::test]
async fn a_domain_can_receive_directly_and_switch_back(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;
    let delivery = |mode: &str| {
        app.put(route!(inboxes::delivery::update, &workspace, &inbox).unwrap())
            .acting_as(&user)
            .json(json!({ "mode": mode }))
    };

    delivery("direct").await.assert_redirect();
    let domain = Identity::first_where(Identity::name.eq("acme.io")).await?.unwrap();
    assert!(domain.receives_directly);
    assert!(!Inbox::find_or_fail(inbox.id).await?.forwarded);
    let mx = domain
        .dns_records()
        .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx))
        .first()
        .await?
        .unwrap();
    assert_eq!(
        (mx.host.as_str(), mx.value.as_str()),
        ("acme.io", "inbound-smtp.eu-west-1.amazonaws.com")
    );
    app.workflow(EnableReceiving { identity_id: domain.id })
        .await
        .assert_completed();
    let rule = fake.receipt_rule("eu-west-1", &rule_name(&domain)).unwrap();
    assert_eq!(rule.recipients, vec!["acme.io".to_owned()]);

    assert!(fake.receive_email("eu-west-1", "support@acme.io", &email("jane@example.com", "Direct", "")));
    app.tick("ses.inbound").await?;
    assert!(
        Conversation::first_where(Conversation::subject.eq("Direct"))
            .await?
            .is_some()
    );

    delivery("forward").await.assert_redirect();
    let domain = Identity::find_or_fail(domain.id).await?;
    assert!(!domain.receives_directly);
    assert!(Inbox::find_or_fail(inbox.id).await?.forwarded);
    assert!(fake.receipt_rule("eu-west-1", &rule_name(&domain)).is_none());
    assert_eq!(
        domain
            .dns_records()
            .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx))
            .count()
            .await?,
        0
    );

    Ok(())
}

#[laravel::test]
async fn a_direct_domain_waits_for_its_mx_before_replies_come_back_to_it(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = receiving(&app, &workspace).await?;
    let fake = app.resolve::<FakeAws>().await;
    let settings = || {
        app.get(route!(inboxes::edit, &workspace, &inbox).unwrap())
            .acting_as(&user)
    };
    settings()
        .await
        .assert_inertia()
        .equals("inbound_mx", None::<String>)
        .equals("receiving.status", "verified");

    app.put(route!(inboxes::delivery::update, &workspace, &inbox)?)
        .acting_as(&user)
        .json(json!({ "mode": "direct" }))
        .await
        .assert_redirect();
    settings()
        .await
        .assert_inertia()
        .equals("direct", true)
        .equals("inbound_mx.host", "acme.io")
        .equals("inbound_mx.status", "pending");

    let conversation = create!(Conversation {
        workspace_id: workspace.id,
        inbox_id: inbox.id,
        number: 7,
        subject: "Hi",
        status: ConversationStatus::Open,
        customer_email: "jane@example.com",
        last_message_at: laravel::now().timestamp(),
    })
    .await?;
    let reply_to = || async {
        app.post(
            route!(
                app::http::handlers::conversations::replies::store,
                &workspace,
                &conversation
            )
            .unwrap(),
        )
        .acting_as(&user)
        .json(json!({ "body": "Hello" }))
        .await
        .assert_redirect();
        fake.sent().last().unwrap().reply_to[0].clone()
    };
    assert_eq!(reply_to().await, "support+c7@in.acme.io", "the MX isn't in place yet");

    let domain = Identity::first_where(Identity::name.eq("acme.io")).await?.unwrap();
    let mut mx = domain
        .dns_records()
        .filter(DnsRecord::purpose.eq(RecordPurpose::InboundMx))
        .first_or_fail()
        .await?;
    update!(mx {
        status: RecordStatus::Verified
    })
    .await?;
    assert_eq!(reply_to().await, "support+c7@acme.io");

    Ok(())
}
