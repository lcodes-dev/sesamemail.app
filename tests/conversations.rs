use app::http::handlers::{conversations, saved_replies};
use app::models::{
    Conversation, ConversationMessage, ConversationStatus, Inbox, MessageKind, Priority, Role, SavedReply, Source,
    User, Workspace,
};
use app::services::aws::FakeAws;
use app::testing::{member, verified_domain};
use laravel::Application;
use laravel::db;
use laravel::model::create;
use laravel::testing::prelude::*;
use serde_json::json;

async fn conversation(workspace: &Workspace) -> laravel::Result<Conversation> {
    let domain = verified_domain(workspace, "acme.io").await?;
    let inbox = create!(Inbox {
        workspace_id: workspace.id,
        identity_id: domain.id,
        name: "Support",
        local_part: "support",
        forwarded: true,
        signature: Some("Acme Support".to_owned()),
    })
    .await?;
    let conversation = create!(Conversation {
        workspace_id: workspace.id,
        inbox_id: inbox.id,
        number: 1042,
        subject: "Wrong VAT number",
        status: ConversationStatus::Open,
        customer_email: "luca@northwind.it",
        customer_name: Some("Luca Ferrari".to_owned()),
        last_message_at: laravel::now().timestamp(),
    })
    .await?;
    create!(ConversationMessage {
        conversation_id: conversation.id,
        workspace_id: workspace.id,
        kind: MessageKind::Inbound,
        from_email: "luca@northwind.it",
        to_addresses: db::Json(vec!["support@acme.io".to_owned()]),
        cc_addresses: db::Json(Vec::<String>::new()),
        subject: "Wrong VAT number",
        text: "Could you send a corrected invoice?",
        message_id_header: Some("first@northwind.it".to_owned()),
        verdicts: db::Json(Default::default()),
        attachments: db::Json(Vec::new()),
    })
    .await?;

    Ok(conversation)
}

#[laravel::test]
async fn members_read_a_conversation_with_its_contact(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let conversation = conversation(&workspace).await?;

    app.get(route!(conversations::show, &workspace, &conversation)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("conversations/Show")
        .equals("conversation.number", 1042)
        .equals("inbox.address", "support@acme.io")
        .has_count("messages", 1)
        .has_count("members", 1);

    let (stranger, theirs) = member(Role::Owner).await?;
    app.get(route!(conversations::show, &workspace, &conversation)?)
        .acting_as(&stranger)
        .await
        .assert_not_found();
    app.post(route!(conversations::notes::store, &theirs, &conversation)?)
        .acting_as(&stranger)
        .json(json!({ "body": "peek" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test]
async fn a_reply_goes_out_threaded_and_waits_on_the_customer(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let conversation = conversation(&workspace).await?;

    app.post(route!(conversations::replies::store, &workspace, &conversation)?)
        .acting_as(&user)
        .json(json!({ "body": "Fixed, here it is." }))
        .await
        .assert_redirect();

    let message = workspace.messages().first_or_fail().await?;
    assert_eq!(message.source, Source::Inbox);
    assert_eq!(message.from_address, "support@acme.io");
    let sent = app.resolve::<FakeAws>().await.sent();
    let email = sent.last().unwrap();
    assert_eq!(email.to, vec!["luca@northwind.it".to_owned()]);
    assert_eq!(email.reply_to, vec!["support+c1042@in.acme.io".to_owned()]);
    assert_eq!(email.subject, "Re: Wrong VAT number");
    assert_eq!(email.text.as_deref(), Some("Fixed, here it is.\n\nAcme Support"));
    assert!(
        email
            .headers
            .contains(&("In-Reply-To".to_owned(), "<first@northwind.it>".to_owned()))
    );

    let conversation = Conversation::find_or_fail(conversation.id).await?;
    assert_eq!(conversation.status, ConversationStatus::Waiting);
    assert_eq!(conversation.assignee_id, Some(user.id));
    assert!(conversation.last_from_us);
    let reply = conversation
        .messages()
        .filter(ConversationMessage::kind.eq(MessageKind::Outbound))
        .first_or_fail()
        .await?;
    assert_eq!(reply.message_id, Some(message.id));

    Ok(())
}

#[laravel::test]
async fn notes_stay_with_the_team(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let conversation = conversation(&workspace).await?;

    app.post(route!(conversations::notes::store, &workspace, &conversation)?)
        .acting_as(&user)
        .json(json!({ "body": "@Giulia the fix ships Thursday" }))
        .await
        .assert_redirect();

    assert_eq!(workspace.messages().count().await?, 0);
    let note = conversation
        .messages()
        .filter(ConversationMessage::kind.eq(MessageKind::Note))
        .first_or_fail()
        .await?;
    assert_eq!(note.author_id, Some(user.id));

    Ok(())
}

#[laravel::test]
async fn status_priority_and_assignee_change_one_at_a_time(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;
    let conversation = conversation(&workspace).await?;
    let path = route!(conversations::update, &workspace, &conversation)?;

    app.put(&path)
        .acting_as(&user)
        .json(json!({ "priority": "high" }))
        .await
        .assert_redirect();
    app.put(&path)
        .acting_as(&user)
        .json(json!({ "status": "closed", "assignee_id": user.id }))
        .await
        .assert_redirect();

    let changed = Conversation::find_or_fail(conversation.id).await?;
    assert_eq!(
        (changed.status, changed.priority, changed.assignee_id),
        (ConversationStatus::Closed, Priority::High, Some(user.id))
    );

    let outsider = User::factory().create().await?;
    app.put(&path)
        .acting_as(&user)
        .json(json!({ "assignee_id": outsider.id }))
        .await
        .assert_status(422);
    app.put(&path)
        .acting_as(&user)
        .json(json!({ "unassign": true }))
        .await
        .assert_redirect();
    assert_eq!(Conversation::find_or_fail(conversation.id).await?.assignee_id, None);

    Ok(())
}

#[laravel::test]
async fn the_team_keeps_saved_replies(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::CampaignManager).await?;

    app.post(route!(saved_replies::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "name": "refund", "body": "Hi {{contact.name}}, your refund is on its way." }))
        .await
        .assert_redirect();
    let reply = SavedReply::query().first_or_fail().await?;
    app.put(route!(saved_replies::update, &workspace, &reply)?)
        .acting_as(&user)
        .json(json!({ "name": "refund", "body": "Refunded." }))
        .await
        .assert_redirect();
    app.get(route!(saved_replies::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .component("saved_replies/Index")
        .equals("saved_replies.0.body", "Refunded.");

    let (stranger, theirs) = member(Role::Owner).await?;
    app.delete(route!(saved_replies::destroy, &theirs, &reply)?)
        .acting_as(&stranger)
        .await
        .assert_not_found();
    app.delete(route!(saved_replies::destroy, &workspace, &reply)?)
        .acting_as(&user)
        .await
        .assert_redirect();
    assert_eq!(SavedReply::query().count().await?, 0);

    Ok(())
}
