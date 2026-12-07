use app::actions::audience::{self, Consent, NewMember};
use app::http::handlers::contact_lists;
use app::jobs::{ImportContacts, SendConfirmation};
use app::models::{
    ConsentKind, ConsentRecord, Contact, ContactImport, ContactList, ImportStatus, MemberStatus, Origin, Role,
    Suppression, SuppressionReason, Workspace,
};
use app::testing::member;
use laravel::http::client::Attachment;
use laravel::model::create;
use laravel::testing::prelude::*;
use laravel::{queue, storage};
use serde_json::json;

async fn list(workspace: &Workspace) -> laravel::Result<ContactList> {
    create!(ContactList {
        workspace_id: workspace.id,
        name: "News",
        double_opt_in: true,
        from_address: Some("news@acme.io"),
    })
    .await
}

async fn upload(
    workspace: &Workspace,
    list: &ContactList,
    fixture: &str,
    attested: bool,
) -> laravel::Result<ContactImport> {
    let import = create!(ContactImport {
        workspace_id: workspace.id,
        list_id: list.id,
        filename: fixture,
        attested: attested,
        status: ImportStatus::Queued,
    })
    .await?;
    storage::put(&import.path(), std::fs::read(format!("tests/fixtures/{fixture}"))?).await?;

    Ok(import)
}

async fn join(list: &ContactList, email: &str) -> laravel::Result<()> {
    let member = NewMember {
        email: email.into(),
        name: None,
        attributes: Default::default(),
    };
    audience::subscribe(list, member, Consent::new(ConsentKind::Api, true))
        .await
        .map(drop)
}

async fn status_of(list: &ContactList, email: &str) -> laravel::Result<Option<MemberStatus>> {
    let contact = list.contacts().query().filter(Contact::email.eq(email)).first().await?;
    match contact {
        Some(contact) => audience::status_of(list, &contact).await,
        None => Ok(None),
    }
}

#[laravel::test]
async fn an_attested_import_subscribes_everyone_it_can_and_counts_the_rest(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("local")?;
    let queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace).await?;
    join(&list, "bob@example.com").await?;
    join(&list, "gone@example.com").await?;
    let gone = workspace
        .contacts()
        .filter(Contact::email.eq("gone@example.com"))
        .first_or_fail()
        .await?;
    audience::unsubscribe(&list, &gone, Consent::new(ConsentKind::Unsubscribed, true)).await?;
    Suppression::add(
        workspace.id,
        "blocked@example.com",
        SuppressionReason::Bounce,
        "test",
        Origin::default(),
    )
    .await?;
    let import = upload(&workspace, &list, "contacts.csv", true).await?;

    app.job(ImportContacts { import_id: import.id })
        .await
        .assert_succeeded();

    let import = ContactImport::find_or_fail(import.id).await?;
    assert_eq!(import.status, ImportStatus::Done);
    assert_eq!(
        (
            import.total,
            import.imported,
            import.updated,
            import.invalid,
            import.duplicates,
            import.suppressed
        ),
        (8, 3, 1, 1, 1, 2)
    );
    assert!(import.finished_at.is_some());
    assert!(!storage::exists(&import.path()).await?);

    for email in [
        "ana@example.com",
        "bob@example.com",
        "carla@example.com",
        "dave@example.com",
    ] {
        assert_eq!(
            status_of(&list, email).await?,
            Some(MemberStatus::Subscribed),
            "{email}"
        );
    }
    assert_eq!(
        status_of(&list, "gone@example.com").await?,
        Some(MemberStatus::Unsubscribed)
    );
    assert_eq!(status_of(&list, "blocked@example.com").await?, None);
    queue.assert_nothing_pushed();

    let ana = workspace
        .contacts()
        .filter(Contact::email.eq("ana@example.com"))
        .first_or_fail()
        .await?;
    assert_eq!(ana.name.as_deref(), Some("Ana Lima"));
    assert_eq!(
        serde_json::Value::Object(ana.attributes.0),
        json!({ "company": "Acme, Inc.", "plan": "pro" })
    );
    let carla = workspace
        .contacts()
        .filter(Contact::email.eq("carla@example.com"))
        .first_or_fail()
        .await?;
    assert_eq!(carla.name.as_deref(), Some("Carla \"CJ\" Jones"));
    assert_eq!(carla.attributes.0["company"], json!("Multi\nline"));

    let attested = ConsentRecord::query()
        .filter(ConsentRecord::kind.eq(ConsentKind::ImportAttested))
        .count()
        .await?;
    assert_eq!(attested, 3);

    Ok(())
}

#[laravel::test]
async fn an_import_without_consent_asks_each_contact_to_confirm(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("local")?;
    let queue = queue::fake();
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace).await?;
    let import = upload(&workspace, &list, "contacts.csv", false).await?;

    app.job(ImportContacts { import_id: import.id })
        .await
        .assert_succeeded();

    assert_eq!(status_of(&list, "ana@example.com").await?, Some(MemberStatus::Pending));
    queue.assert_pushed_times::<SendConfirmation>(6);
    assert!(!ConsentRecord::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn a_file_without_an_email_column_fails_with_a_reason(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("local")?;
    let (_, workspace) = member(Role::Owner).await?;
    let list = list(&workspace).await?;
    let import = upload(&workspace, &list, "no-email.csv", true).await?;

    app.job(ImportContacts { import_id: import.id })
        .await
        .assert_succeeded();

    let import = ContactImport::find_or_fail(import.id).await?;
    assert_eq!(import.status, ImportStatus::Failed);
    assert_eq!(import.error.as_deref(), Some("The file needs an email column."));
    assert!(!workspace.contacts().exists().await?);

    Ok(())
}

#[laravel::test]
async fn uploading_a_csv_queues_the_import_and_the_list_shows_it(app: Application) -> laravel::Result<()> {
    let disk = storage::fake("local")?;
    let queue = queue::fake();
    let (user, workspace) = member(Role::CampaignManager).await?;
    let list = list(&workspace).await?;

    app.post(route!(contact_lists::contact_imports::store, &workspace, &list)?)
        .acting_as(&user)
        .attach("file", Attachment::from_path("tests/fixtures/contacts.csv"))
        .form([("attested", "1")])
        .await
        .assert_redirect();

    let import = ContactImport::query().first_or_fail().await?;
    assert_eq!(
        (import.filename.as_str(), import.attested, import.created_by),
        ("contacts.csv", true, Some(user.id))
    );
    disk.assert_exists(&import.path()).await;
    queue.assert_pushed_where::<ImportContacts>(|job| job.import_id == import.id);

    app.get(route!(contact_lists::show, &workspace, &list)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("import.status", "queued");

    Ok(())
}

#[laravel::test]
async fn developers_cannot_import(app: Application) -> laravel::Result<()> {
    let _disk = storage::fake("local")?;
    let (user, workspace) = member(Role::Developer).await?;
    let list = list(&workspace).await?;

    app.post(route!(contact_lists::contact_imports::store, &workspace, &list)?)
        .acting_as(&user)
        .attach("file", Attachment::from_path("tests/fixtures/contacts.csv"))
        .form([("attested", "1")])
        .await
        .assert_forbidden();

    Ok(())
}
