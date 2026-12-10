use app::http::handlers::inboxes;
use app::models::{
    Conversation, ConversationMessage, ConversationStatus, Identity, IdentityStatus, Inbox, MessageKind, Priority,
    Role, Workspace,
};
use app::testing::{member, verified_domain};
use app::workflows::{EnableReceiving, VerifyIdentity};
use laravel::Application;
use laravel::db;
use laravel::model::{create, update};
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::json;

async fn inbox(workspace: &Workspace, forwarded: bool) -> laravel::Result<Inbox> {
    let domain = verified_domain(workspace, "acme.io").await?;

    create!(Inbox {
        workspace_id: workspace.id,
        identity_id: domain.id,
        name: "Support",
        local_part: "support",
        forwarded: forwarded,
    })
    .await
}

async fn conversation(inbox: &Inbox, number: i32, status: ConversationStatus) -> laravel::Result<Conversation> {
    create!(Conversation {
        workspace_id: inbox.workspace_id,
        inbox_id: inbox.id,
        number: number,
        subject: format!("Question {number}"),
        status: status,
        customer_email: "jane@example.com",
        last_message_at: laravel::now().timestamp(),
    })
    .await
}

#[laravel::test]
async fn creating_an_inbox_sets_up_receiving_for_its_domain(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Developer).await?;
    let domain = verified_domain(&workspace, "acme.io").await?;

    app.post(route!(inboxes::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "name": "Support",
            "local_part": "Support",
            "identity_id": domain.id,
            "forwarded": true,
            "auto_reply": false,
        }))
        .await
        .assert_redirect();

    let inbox = Inbox::query().first_or_fail().await?;
    assert_eq!((inbox.local_part.as_str(), inbox.forwarded), ("support", true));
    let sub_domain = Identity::first_where(Identity::name.eq("in.acme.io")).await?.unwrap();
    assert!(sub_domain.receiving);
    workflows.assert_started::<VerifyIdentity>();
    workflows.assert_started::<EnableReceiving>();

    app.post(route!(inboxes::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "name": "Help",
            "local_part": "support",
            "identity_id": domain.id,
            "forwarded": false,
            "auto_reply": false,
        }))
        .await
        .assert_invalid(&["local_part"]);
    assert_eq!(Identity::query().filter(Identity::receiving.eq(true)).count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn inboxes_need_a_verified_domain_and_a_plain_address(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let mut domain = verified_domain(&workspace, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verifying
    })
    .await?;

    app.post(route!(inboxes::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "name": "Support",
            "local_part": "support+x",
            "identity_id": domain.id,
            "forwarded": true,
            "auto_reply": false,
        }))
        .await
        .assert_invalid(&["local_part", "identity_id"]);

    Ok(())
}

#[laravel::test]
async fn campaign_managers_work_inboxes_but_cannot_create_them(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let inbox = inbox(&workspace, true).await?;

    app.get(route!(inboxes::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .equals("can_manage", false);
    app.post(route!(inboxes::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "name": "Hello",
            "local_part": "hello",
            "identity_id": inbox.identity_id,
            "forwarded": true,
            "auto_reply": false,
        }))
        .await
        .assert_forbidden();
    app.delete(route!(inboxes::destroy, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn the_inbox_lists_conversations_by_view(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = inbox(&workspace, true).await?;
    let mut mine = conversation(&inbox, 1, ConversationStatus::Open).await?;
    update!(mine {
        assignee_id: Some(user.id),
        priority: Priority::Urgent,
    })
    .await?;
    conversation(&inbox, 2, ConversationStatus::Open).await?;
    conversation(&inbox, 3, ConversationStatus::Waiting).await?;
    conversation(&inbox, 4, ConversationStatus::Spam).await?;

    app.get(route!(inboxes::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("inboxes/Index")
        .equals("view", "open")
        .has_count("conversations.data", 2)
        .equals("counts.mine", 1)
        .equals("counts.unassigned", 1)
        .equals("counts.waiting", 1)
        .equals("counts.spam", 1)
        .equals(
            "inboxes",
            json!([{ "id": inbox.id, "name": "Support", "address": "support@acme.io", "open": 2 }]),
        )
        .equals("workspace.waiting_conversations", 2);

    let url = format!("{}?view=mine&priority=urgent", route!(inboxes::index, &workspace)?);
    app.get(url)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("conversations.data", 1)
        .first("conversations.data", |row| {
            row.equals("number", 1).equals("assignee.id", user.id).etc()
        });

    let url = format!("{}?view=waiting&q=QUESTION%203", route!(inboxes::index, &workspace)?);
    app.get(url)
        .acting_as(&user)
        .await
        .assert_inertia()
        .has_count("conversations.data", 1);

    Ok(())
}

#[laravel::test]
async fn setting_up_a_forward_walks_through_its_steps(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = inbox(&workspace, true).await?;

    app.get(route!(inboxes::show, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("inboxes/Show")
        .equals("address", "support@acme.io")
        .equals("receiving_address", "support@in.acme.io")
        .equals("inbox.forward_set_up_at", None::<String>)
        .equals("first_email", None::<String>);

    app.post(route!(inboxes::forward::store, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(Inbox::find_or_fail(inbox.id).await?.forward_set_up_at.is_some());

    app.post(route!(inboxes::forward_confirmation::store, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert!(Inbox::find_or_fail(inbox.id).await?.forward_confirmed_at.is_some());

    app.delete(route!(inboxes::forward::destroy, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    let reset = Inbox::find_or_fail(inbox.id).await?;
    assert!(reset.forward_set_up_at.is_none() && reset.forward_confirmed_at.is_none());

    Ok(())
}

#[laravel::test]
async fn inbox_settings_are_saved_and_inboxes_deleted(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Admin).await?;
    let inbox = inbox(&workspace, false).await?;
    conversation(&inbox, 1, ConversationStatus::Open).await?;

    app.get(route!(inboxes::edit, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("inboxes/Edit")
        .equals("saved_replies", 0);

    app.put(route!(inboxes::update, &workspace, &inbox)?)
        .acting_as(&user)
        .json(json!({
            "name": "Help desk",
            "signature": "Acme Support",
            "auto_reply": true,
            "auto_reply_text": "Got it (#{{conversation.number}}).",
        }))
        .await
        .assert_redirect();
    let saved = Inbox::find_or_fail(inbox.id).await?;
    assert_eq!(saved.name, "Help desk");
    assert!(saved.auto_reply);

    app.delete(route!(inboxes::destroy, &workspace, &inbox)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(Inbox::query().count().await?, 0);
    assert_eq!(Conversation::query().count().await?, 0);

    Ok(())
}

#[laravel::test]
async fn other_workspaces_inboxes_are_not_found(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let inbox = inbox(&workspace, true).await?;
    let (stranger, theirs) = member(Role::Owner).await?;

    app.get(route!(inboxes::edit, &theirs, &inbox)?)
        .acting_as(&stranger)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn switching_to_a_forward_waits_for_email_to_the_public_address(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let inbox = inbox(&workspace, false).await?;
    let first = conversation(&inbox, 1, ConversationStatus::Open).await?;
    let email = |to: &str| {
        create!(ConversationMessage {
            conversation_id: first.id,
            workspace_id: workspace.id,
            kind: MessageKind::Inbound,
            from_email: "jane@example.com",
            to_addresses: db::Json(vec![to.to_owned()]),
            cc_addresses: db::Json(Vec::<String>::new()),
            subject: "Hi",
            text: "Hello",
            verdicts: db::Json(Default::default()),
            attachments: db::Json(Vec::new()),
        })
    };
    email("support@in.acme.io").await?;

    app.put(route!(inboxes::delivery::update, &workspace, &inbox)?)
        .acting_as(&user)
        .json(json!({ "mode": "forward" }))
        .await
        .assert_redirect();
    assert!(Inbox::find_or_fail(inbox.id).await?.forwarded);

    let show = || {
        app.get(route!(inboxes::show, &workspace, &inbox).unwrap())
            .acting_as(&user)
    };
    show().await.assert_inertia().equals("first_email", None::<String>);

    email("support@acme.io").await?;
    show()
        .await
        .assert_inertia()
        .equals("first_email.to_addresses.0", "support@acme.io");

    Ok(())
}
