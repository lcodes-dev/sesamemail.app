package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"
	"uuid"

	"app/models"
	"app/tests"
	"app/workflows"
)

func supportInbox(client *laraveltest.Client, workspace *models.Workspace, forwarded bool) models.Inbox {
	domain := tests.VerifiedDomain(client, workspace, "acme.io")
	inbox := models.Inbox{WorkspaceID: workspace.ID, IdentityID: domain.ID, Name: "Support", LocalPart: "support", Forwarded: forwarded, Kind: models.SupportInbox}
	check(model.Create(client.Context(), &inbox))

	return inbox
}

func openConversation(client *laraveltest.Client, inbox *models.Inbox, number int32, status models.ConversationStatus) models.Conversation {
	conversation := models.Conversation{
		WorkspaceID:   inbox.WorkspaceID,
		InboxID:       inbox.ID,
		Number:        number,
		Subject:       fmt.Sprintf("Question %d", number),
		Status:        status,
		CustomerEmail: "jane@example.com",
		LastMessageAt: date.Now(client.Context()),
	}
	check(model.Create(client.Context(), &conversation))

	return conversation
}

func inboxesPath(workspace *models.Workspace) string { return "/w/" + workspace.Slug + "/inboxes" }

func inboxPath(workspace *models.Workspace, inbox *models.Inbox) string {
	return inboxesPath(workspace) + "/" + inbox.ID.String()
}

func TestCreatingAnInboxSetsUpReceivingForItsDomain(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Member)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	as := client.ActingAs(&user)

	as.PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Support", "local_part": "Support", "identity_id": domain.ID, "forwarded": true, "auto_reply": false,
	}).AssertRedirectContains("/inboxes/")

	ctx := client.Context()
	inbox := must(model.Query[models.Inbox]().First(ctx))
	if inbox.LocalPart != "support" || !inbox.Forwarded {
		t.Errorf("inbox = %s %v", inbox.LocalPart, inbox.Forwarded)
	}
	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(ctx))
	if !subDomain.Receiving {
		t.Error("the sub-domain isn't receiving")
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == subDomain.ID })
	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == subDomain.ID })

	as.PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Help", "local_part": "support", "identity_id": domain.ID, "forwarded": false, "auto_reply": false,
	}).AssertInvalid("local_part")
	if count := must(model.Query[models.Identity]().WhereEq("receiving", true).Count(ctx)); count != 1 {
		t.Errorf("receiving sub-domains = %d", count)
	}
}

func TestInboxesNeedAVerifiedDomainAndAPlainAddress(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"status": models.IdentityVerifying}))

	client.ActingAs(&user).PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Support", "local_part": "support+x", "identity_id": domain.ID, "forwarded": true, "auto_reply": false,
	}).AssertInvalid("local_part", "identity_id")
}

func TestMembersCreateAndManageInboxes(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	inbox := supportInbox(client, &workspace, true)
	as := client.ActingAs(&user)

	as.Get(inboxesPath(&workspace)).AssertOK().AssertProp("can_manage", true)
	as.PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Hello", "local_part": "hello", "identity_id": inbox.IdentityID, "forwarded": true, "auto_reply": false,
	}).AssertRedirectContains(inboxesPath(&workspace) + "/")
	as.DeleteJSON(inboxPath(&workspace, &inbox), nil).AssertRedirect(inboxesPath(&workspace))
}

func TestTheInboxListsConversationsByView(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	mine := openConversation(client, &inbox, 1, models.ConversationOpen)
	check(model.Update(client.Context(), &mine, db.Values{"assignee_id": user.ID, "priority": models.Urgent}))
	unread := openConversation(client, &inbox, 2, models.ConversationOpen)
	check(model.Update(client.Context(), &unread, db.Values{"unread": true}))
	openConversation(client, &inbox, 3, models.ConversationWaiting)
	openConversation(client, &inbox, 4, models.ConversationSpam)
	as := client.ActingAs(&user)

	as.Get(inboxesPath(&workspace)).
		AssertInertia("inboxes/Index").
		AssertProp("view", "all").
		AssertProp("counts.all", 3).
		AssertProp("counts.unread", 1).
		AssertProp("counts.mine", 1).
		AssertProp("counts.unassigned", 1).
		AssertProp("counts.waiting", 1).
		AssertProp("counts.spam", 1).
		AssertProp("inboxes.0.address", "support@acme.io").
		AssertProp("inboxes.0.unread", 1).
		AssertProp("workspace.unread_conversations", 1).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("conversations.data", 3).Etc() })

	as.Get(inboxesPath(&workspace) + "?view=unread").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("conversations.data", 1).Etc() })

	as.Get(inboxesPath(&workspace) + "?view=mine&priority=urgent").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("conversations.data", 1).First("conversations.data", func(row *webtest.JSON) {
				row.Equals("number", 1).Equals("assignee.id", user.ID.String()).Etc()
			}).Etc()
		})

	as.Get(inboxesPath(&workspace) + "?view=waiting&q=QUESTION%203").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("conversations.data", 1).Etc() })
}

func TestSettingUpAForwardWalksThroughItsSteps(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	as := client.ActingAs(&user)
	path := inboxPath(&workspace, &inbox)
	ctx := client.Context()

	as.Get(path).
		AssertInertia("inboxes/Show").
		AssertProp("address", "support@acme.io").
		AssertProp("receiving_address", "support@in.acme.io").
		AssertProp("inbox.forward_set_up_at", nil).
		AssertProp("first_email", nil)

	as.Post(path+"/forward", nil).AssertRedirect(path)
	if must(model.Find[models.Inbox](ctx, inbox.ID)).ForwardSetUpAt == nil {
		t.Error("the forward wasn't recorded")
	}
	as.Post(path+"/forward-confirmation", nil).AssertRedirect(path)
	if must(model.Find[models.Inbox](ctx, inbox.ID)).ForwardConfirmedAt == nil {
		t.Error("the confirmation wasn't recorded")
	}
	as.Delete(path + "/forward").AssertRedirect(path)
	reset := must(model.Find[models.Inbox](ctx, inbox.ID))
	if reset.ForwardSetUpAt != nil || reset.ForwardConfirmedAt != nil {
		t.Error("the forward wasn't reset")
	}
}

func TestInboxSettingsAreSavedAndInboxesDeleted(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	inbox := supportInbox(client, &workspace, false)
	openConversation(client, &inbox, 1, models.ConversationOpen)
	as := client.ActingAs(&user)
	path := inboxPath(&workspace, &inbox)
	ctx := client.Context()

	as.Get(path+"/edit").AssertInertia("inboxes/Edit").AssertProp("saved_replies", 0)

	as.PutJSON(path, map[string]any{
		"name": "Help desk", "kind": "support", "signature": "Acme Support", "auto_reply": true, "auto_reply_text": "Got it (#{{conversation.number}}).",
		"close_email": true, "close_email_text": "We closed #{{conversation.number}}.",
	}).AssertRedirect(path + "/edit")
	saved := must(model.Find[models.Inbox](ctx, inbox.ID))
	if saved.Name != "Help desk" || !saved.AutoReply || !saved.CloseEmail || *saved.CloseEmailText != "We closed #{{conversation.number}}." {
		t.Errorf("inbox = %s %v %v", saved.Name, saved.AutoReply, saved.CloseEmail)
	}

	as.DeleteJSON(path, nil).AssertRedirect(inboxesPath(&workspace))
	if inboxes, conversations := must(model.Query[models.Inbox]().Count(ctx)), must(model.Query[models.Conversation]().Count(ctx)); inboxes+conversations != 0 {
		t.Errorf("left %d inboxes, %d conversations", inboxes, conversations)
	}
}

func TestOtherWorkspacesInboxesAreNotFound(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	stranger, theirs := tests.Member(client, models.Owner)

	client.ActingAs(&stranger).Get(inboxPath(&theirs, &inbox) + "/edit").AssertNotFound()
}

func TestAnInboxListsItsOwnSectionsAndFilters(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	mine := openConversation(client, &inbox, 1, models.ConversationOpen)
	check(model.Update(client.Context(), &mine, db.Values{"assignee_id": user.ID}))
	openConversation(client, &inbox, 2, models.ConversationOpen)
	openConversation(client, &inbox, 3, models.ConversationWaiting)
	as := client.ActingAs(&user)
	path := inboxesPath(&workspace) + "?inbox=" + inbox.ID.String()

	as.Get(path).
		AssertProp("view", "open").
		AssertProp("counts.open", 2).
		AssertProp("open", nil).
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("conversations.data", 2).Etc() })

	as.Get(path + "&assignee=unassigned").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("conversations.data", 1).First("conversations.data", func(row *webtest.JSON) {
				row.Equals("number", 2).Etc()
			}).Etc()
		})

	as.Get(path + "&sort=oldest").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("conversations.data", func(row *webtest.JSON) { row.Equals("number", 1).Etc() }).Etc()
		})

	as.Get(path+"&conversation="+mine.ID.String()).AssertProp("open.conversation.number", 1)
}

func TestPickedConversationsChangeTogether(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	inbox := supportInbox(client, &workspace, true)
	first := openConversation(client, &inbox, 1, models.ConversationOpen)
	second := openConversation(client, &inbox, 2, models.ConversationOpen)
	as := client.ActingAs(&user).WithHeader("Referer", inboxesPath(&workspace))
	path := "/w/" + workspace.Slug + "/conversation-batches"
	ctx := client.Context()

	as.PostJSON(path, map[string]any{"ids": []uuid.UUID{first.ID, second.ID}, "assignee_id": user.ID}).
		AssertRedirect(inboxesPath(&workspace))
	for _, id := range []uuid.UUID{first.ID, second.ID} {
		if assignee := must(model.Find[models.Conversation](ctx, id)).AssigneeID; assignee == nil || *assignee != user.ID {
			t.Errorf("assignee = %v", assignee)
		}
	}

	as.PostJSON(path, map[string]any{"ids": []uuid.UUID{first.ID}, "status": "spam"}).AssertRedirect(inboxesPath(&workspace))
	if status := must(model.Find[models.Conversation](ctx, first.ID)).Status; status != models.ConversationSpam {
		t.Errorf("status = %s", status)
	}

	_, theirs := tests.Member(client, models.Owner)
	elsewhere := supportInbox(client, &theirs, true)
	stranger := openConversation(client, &elsewhere, 9, models.ConversationOpen)
	as.PostJSON(path, map[string]any{"ids": []uuid.UUID{stranger.ID}, "status": "closed"})
	if status := must(model.Find[models.Conversation](ctx, stranger.ID)).Status; status != models.ConversationOpen {
		t.Error("a batch changed another workspace's conversation")
	}
}
