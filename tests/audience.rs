use app::http::handlers::contact_lists;
use app::models::{
    ApiKey, ConsentKind, ConsentRecord, ContactList, MemberStatus, Role, Scope, Workspace, WorkspaceMode,
};
use app::testing::{member, verified_domain};
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use serde_json::json;

async fn list(workspace: &Workspace, double_opt_in: bool) -> laravel::Result<ContactList> {
    create!(ContactList {
        workspace_id: workspace.id,
        name: "News",
        double_opt_in: double_opt_in,
        from_address: Some("news@acme.io"),
    })
    .await
}

async fn status_of(list: &ContactList, email: &str) -> laravel::Result<Option<MemberStatus>> {
    let contacts = list.contacts().joined().get().await?;

    Ok(contacts
        .into_iter()
        .find(|contact| contact.email == email)
        .map(|contact| contact.join.status))
}

#[laravel::test]
async fn campaign_managers_create_lists_with_a_verified_sender(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    verified_domain(&workspace, "acme.io").await?;

    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "News", "double_opt_in": true, "from_address": "nobody@elsewhere.io" }))
        .await
        .assert_invalid(&["from_address"]);
    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "News", "double_opt_in": true }))
        .await
        .assert_invalid(&["from_address"]);
    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "News", "double_opt_in": true, "from_address": "News@Acme.io" }))
        .await
        .assert_redirect();

    let list = workspace.contact_lists().first_or_fail().await?;
    assert_eq!(list.from_address.as_deref(), Some("news@acme.io"));
    assert!(list.double_opt_in);

    Ok(())
}

#[laravel::test]
async fn tenant_lists_always_ask_to_confirm(app: Application) -> laravel::Result<()> {
    let (user, mut workspace) = member(Role::Owner).await?;
    update!(workspace {
        mode: WorkspaceMode::Tenant
    })
    .await?;

    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "News", "double_opt_in": false }))
        .await
        .assert_invalid(&["double_opt_in"]);

    Ok(())
}

#[laravel::test]
async fn new_members_of_a_double_opt_in_list_wait_for_confirmation(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;
    let list = list(&workspace, true).await?;

    app.post(route!(contact_lists::contacts::store, &workspace, &list)?)
        .acting_as(&user)
        .json(json!({ "email": "Ana@Example.com", "name": "Ana" }))
        .await
        .assert_redirect();
    assert_eq!(status_of(&list, "ana@example.com").await?, Some(MemberStatus::Pending));
    assert!(!ConsentRecord::query().exists().await?);

    app.post(route!(contact_lists::contacts::store, &workspace, &list)?)
        .acting_as(&user)
        .json(json!({ "email": "ana@example.com", "attested": true }))
        .await
        .assert_redirect();
    assert_eq!(
        status_of(&list, "ana@example.com").await?,
        Some(MemberStatus::Subscribed)
    );
    let consent = ConsentRecord::query().first_or_fail().await?;
    assert_eq!(consent.kind, ConsentKind::Admin);
    assert_eq!(consent.list_id, Some(list.id));

    let contact = workspace.contacts().first_or_fail().await?;
    assert_eq!(contact.name.as_deref(), Some("Ana"));

    Ok(())
}

#[laravel::test]
async fn single_opt_in_lists_subscribe_straight_away(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, false).await?;

    app.post(route!(contact_lists::contacts::store, &workspace, &list)?)
        .acting_as(&user)
        .json(json!({ "email": "bo@example.com" }))
        .await
        .assert_redirect();
    assert_eq!(
        status_of(&list, "bo@example.com").await?,
        Some(MemberStatus::Subscribed)
    );

    let contact = workspace.contacts().first_or_fail().await?;
    app.delete(route!(contact_lists::contacts::destroy, &workspace, &list, &contact)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(status_of(&list, "bo@example.com").await?, None);
    assert!(workspace.contacts().exists().await?);

    Ok(())
}

#[laravel::test]
async fn viewers_see_lists_but_cannot_change_them(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;
    let list = list(&workspace, false).await?;

    app.get(route!(contact_lists::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("contact_lists/Index")
        .has_count("lists", 1)
        .equals("can_edit", false);
    app.get(route!(contact_lists::show, &workspace, &list)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("contact_lists/Show");
    app.post(route!(contact_lists::contacts::store, &workspace, &list)?)
        .acting_as(&user)
        .json(json!({ "email": "a@example.com" }))
        .await
        .assert_forbidden();
    app.delete(route!(contact_lists::destroy, &workspace, &list)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn other_workspaces_lists_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (_, other) = member(Role::Owner).await?;
    let theirs = list(&other, false).await?;

    app.get(format!("/w/{}/contact-lists/{}", workspace.slug, theirs.id))
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn the_api_lists_and_upserts_contacts(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let list = list(&workspace, true).await?;
    let (_, full) = ApiKey::issue(&workspace, "App", Scope::Full, &user).await?;
    let (_, reader) = ApiKey::issue(&workspace, "Reader", Scope::Read, &user).await?;

    app.post(format!("/v1/lists/{}/contacts", list.id))
        .token(&reader)
        .json(json!({ "email": "cy@example.com" }))
        .await
        .assert_forbidden();
    app.post(format!("/v1/lists/{}/contacts", list.id))
        .token(&full)
        .json(json!({ "email": "cy@example.com", "attributes": { "plan": "pro" } }))
        .await
        .assert_ok()
        .assert_json_path("status", "pending");
    app.post(format!("/v1/lists/{}/contacts", list.id))
        .token(&full)
        .json(json!({
            "email": "cy@example.com",
            "attributes": { "city": "Turin" },
            "consent": { "attested": true, "ip": "203.0.113.9", "source": "signup form" },
        }))
        .await
        .assert_ok()
        .assert_json_path("status", "subscribed")
        .assert_json_path("contact.attributes.plan", "pro")
        .assert_json_path("contact.attributes.city", "Turin");
    let consent = ConsentRecord::query().first_or_fail().await?;
    assert_eq!(consent.kind, ConsentKind::Api);
    assert_eq!(consent.ip.as_deref(), Some("203.0.113.9"));

    app.get("/v1/lists")
        .token(&reader)
        .await
        .assert_ok()
        .assert_json_path("data.0.name", "News")
        .assert_json_path("data.0.contacts_count", 1);

    app.delete(format!("/v1/lists/{}/contacts/CY@example.com", list.id))
        .token(&full)
        .await
        .assert_status(204);
    assert_eq!(status_of(&list, "cy@example.com").await?, None);

    Ok(())
}

#[laravel::test]
async fn the_api_never_reaches_other_workspaces_lists(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let (_, other) = member(Role::Owner).await?;
    let theirs = list(&other, false).await?;
    let (_, full) = ApiKey::issue(&workspace, "App", Scope::Full, &user).await?;

    app.post(format!("/v1/lists/{}/contacts", theirs.id))
        .token(&full)
        .json(json!({ "email": "a@example.com" }))
        .await
        .assert_not_found();

    Ok(())
}
