package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestInboxesAreSharedUnlessMadeForSupport(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	ctx := client.Context()
	create := func(name, local string, extra map[string]any) {
		form := map[string]any{"name": name, "local_part": local, "identity_id": domain.ID, "forwarded": false, "auto_reply": false}
		for key, value := range extra {
			form[key] = value
		}
		client.ActingAs(&user).PostJSON(inboxesPath(&workspace), form).AssertRedirectContains("/inboxes/")
	}

	create("Replies", "hello", nil)
	create("Support", "support", map[string]any{"kind": "support"})

	if kind := must(model.Query[models.Inbox]().WhereEq("local_part", "hello").First(ctx)).Kind; kind != models.SharedInbox {
		t.Errorf("default kind = %s", kind)
	}
	if kind := must(model.Query[models.Inbox]().WhereEq("local_part", "support").First(ctx)).Kind; kind != models.SupportInbox {
		t.Errorf("support kind = %s", kind)
	}
	client.ActingAs(&user).PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Odd", "local_part": "odd", "identity_id": domain.ID, "kind": "helpdesk",
	}).AssertInvalid("kind")
}

func TestASharedInboxOnlyKeepsConversationsOpenOrArchived(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	ctx := client.Context()
	must(model.Query[models.Inbox]().WhereEq("id", conversation.InboxID).Update(ctx, db.Values{
		"kind": models.SharedInbox, "close_email": true, "close_email_text": "Closed #{{conversation.number}}.",
	}))
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)
	fake := tests.FakeAWS(client)

	as.PostJSON(path+"/replies", map[string]any{"body": "Thanks!"}).AssertRedirect(path)
	replied := must(model.Find[models.Conversation](ctx, conversation.ID))
	if replied.Status != models.ConversationOpen || replied.AssigneeID != nil {
		t.Errorf("after a reply: status %s, assignee %v", replied.Status, replied.AssigneeID)
	}

	as.PutJSON(path, map[string]any{"status": "waiting"}).AssertInvalid("status")
	as.PutJSON(path, map[string]any{"priority": "high"}).AssertInvalid("priority")
	as.PutJSON(path, map[string]any{"assignee_id": user.ID}).AssertInvalid("assignee_id")

	as.PutJSON(path, map[string]any{"status": "closed"}).AssertRedirect(path)
	if status := must(model.Find[models.Conversation](ctx, conversation.ID)).Status; status != models.ConversationClosed {
		t.Errorf("archived status = %s", status)
	}
	if sent := len(fake.Sent()); sent != 1 {
		t.Errorf("sent %d emails, want only the reply (no closing email)", sent)
	}
}
