use app::actions::audience::{self, Consent, NewMember};
use app::jobs::SendConfirmation;
use app::models::{ConsentKind, ConsentRecord, Contact, ContactList, MemberStatus, Message, Role, Source, Workspace};
use app::testing::{member, verified_domain};
use laravel::model::create;
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

async fn list(workspace: &Workspace, name: &str) -> laravel::Result<ContactList> {
    create!(ContactList {
        workspace_id: workspace.id,
        name: name,
        double_opt_in: true,
        from_address: Some("news@acme.io"),
    })
    .await
}

async fn pending(list: &ContactList, email: &str) -> laravel::Result<Contact> {
    let member = NewMember {
        email: email.into(),
        name: None,
        attributes: Default::default(),
    };
    let (contact, _) = audience::subscribe(list, member, Consent::new(ConsentKind::Api, false)).await?;

    Ok(contact)
}

async fn subscribed(list: &ContactList, email: &str) -> laravel::Result<Contact> {
    let member = NewMember {
        email: email.into(),
        name: None,
        attributes: Default::default(),
    };
    let (contact, _) = audience::subscribe(list, member, Consent::new(ConsentKind::Api, true)).await?;

    Ok(contact)
}

#[laravel::test]
async fn pending_members_get_a_confirmation_email_from_the_list_sender(app: Application) -> laravel::Result<()> {
    let queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    verified_domain(&workspace, "acme.io").await?;
    let list = list(&workspace, "Product news").await?;

    let contact = pending(&list, "ana@example.com").await?;
    queue.assert_pushed_where::<SendConfirmation>(|job| job.contact_id == contact.id && job.list_id == list.id);

    app.job(SendConfirmation {
        list_id: list.id,
        contact_id: contact.id,
    })
    .await
    .assert_succeeded();

    let message = Message::query().first_or_fail().await?;
    assert_eq!(message.source, Source::System);
    assert_eq!(message.from_address, "news@acme.io");
    assert_eq!(message.recipients_preview, "ana@example.com");
    let member = list.contacts().joined().find(contact.id).await?.unwrap();
    assert!(member.join.confirm_sent_at.is_some());

    Ok(())
}

#[laravel::test]
async fn a_confirmation_the_pipeline_refuses_is_dropped(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, "News").await?;
    let contact = pending(&list, "ana@example.com").await?;

    app.job(SendConfirmation {
        list_id: list.id,
        contact_id: contact.id,
    })
    .await
    .assert_succeeded();

    assert!(!Message::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn the_signed_link_confirms_with_a_click_not_a_visit(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, "News").await?;
    let contact = pending(&list, "ana@example.com").await?;
    let url = audience::confirmation_url(&contact, &list)?;

    app.get(&url)
        .await
        .assert_inertia()
        .component("public/Confirmation")
        .equals("status", "pending");
    assert_eq!(audience::status_of(&list, &contact).await?, Some(MemberStatus::Pending));

    app.post(&url).header("user-agent", "Mail/1.0").await.assert_redirect();
    assert_eq!(
        audience::status_of(&list, &contact).await?,
        Some(MemberStatus::Subscribed)
    );
    let consent = ConsentRecord::query().first_or_fail().await?;
    assert_eq!(consent.kind, ConsentKind::Confirmed);
    assert_eq!(consent.user_agent.as_deref(), Some("Mail/1.0"));

    app.post(format!("/c/{}/{}", contact.id, list.id))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn confirmation_links_expire_after_a_week(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, "News").await?;
    let contact = pending(&list, "ana@example.com").await?;
    let url = audience::confirmation_url(&contact, &list)?;

    app.travel(8.days());

    app.post(&url).await.assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn one_click_unsubscribes_without_a_session(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, "News").await?;
    let contact = subscribed(&list, "ana@example.com").await?;
    let url = audience::unsubscribe_url(&contact, &list)?;

    app.get(&url)
        .await
        .assert_inertia()
        .component("public/Unsubscribe")
        .equals("status", "subscribed");

    app.post(&url).body("List-Unsubscribe=One-Click").await.assert_ok();
    app.post(&url).await.assert_ok();
    assert_eq!(
        audience::status_of(&list, &contact).await?,
        Some(MemberStatus::Unsubscribed)
    );
    let kinds = ConsentRecord::query()
        .order_by(ConsentRecord::id.asc())
        .pluck(ConsentRecord::kind)
        .await?;
    assert_eq!(kinds, [ConsentKind::Api, ConsentKind::Unsubscribed]);

    app.post(format!("/u/{}/{}", contact.id, list.id))
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn a_link_never_mixes_workspaces(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let (_, other) = member(Role::Owner).await?;
    let ours = list(&workspace, "News").await?;
    let theirs = list(&other, "Theirs").await?;
    let contact = subscribed(&ours, "ana@example.com").await?;

    app.post(&audience::unsubscribe_url(&contact, &theirs)?)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn the_preference_page_moves_a_contact_between_lists(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let news = list(&workspace, "News").await?;
    let offers = list(&workspace, "Offers").await?;
    let contact = subscribed(&news, "ana@example.com").await?;
    subscribed(&offers, "ana@example.com").await?;
    audience::unsubscribe(&offers, &contact, Consent::new(ConsentKind::Unsubscribed, true)).await?;
    let url = audience::preferences_url(&contact)?;

    app.get(&url)
        .await
        .assert_inertia()
        .component("public/Preferences")
        .has_count("lists", 2);

    app.put(&url)
        .json(json!({ "lists": { news.id.to_string(): false, offers.id.to_string(): true } }))
        .await
        .assert_redirect();
    assert_eq!(
        audience::status_of(&news, &contact).await?,
        Some(MemberStatus::Unsubscribed)
    );
    assert_eq!(
        audience::status_of(&offers, &contact).await?,
        Some(MemberStatus::Subscribed)
    );

    Ok(())
}
