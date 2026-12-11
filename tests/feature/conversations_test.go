package feature_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/dns"
	"app/models"
	"app/tests"
)

func vatConversation(client *laraveltest.Client, workspace *models.Workspace) models.Conversation {
	ctx := client.Context()
	domain := tests.VerifiedDomain(client, workspace, "acme.io")
	inbox := models.Inbox{
		WorkspaceID: workspace.ID, IdentityID: domain.ID, Name: "Support", LocalPart: "support", Forwarded: true, Kind: models.SupportInbox,
		Signature: new("Acme Support"),
	}
	check(model.Create(ctx, &inbox))
	conversation := models.Conversation{
		WorkspaceID: workspace.ID, InboxID: inbox.ID, Number: 1042, Subject: "Wrong VAT number",
		Status: models.ConversationOpen, CustomerEmail: "luca@northwind.it", CustomerName: new("Luca Ferrari"),
		LastMessageAt: date.Now(ctx),
	}
	check(model.Create(ctx, &conversation))
	check(model.Create(ctx, &models.ConversationMessage{
		ConversationID:  conversation.ID,
		WorkspaceID:     workspace.ID,
		Kind:            models.InboundMessage,
		FromEmail:       "luca@northwind.it",
		ToAddresses:     db.NewJSON([]string{"support@acme.io"}),
		CcAddresses:     db.NewJSON([]string{}),
		Subject:         "Wrong VAT number",
		Text:            "Could you send a corrected invoice?",
		MessageIDHeader: new("first@northwind.it"),
		Attachments:     db.NewJSON([]models.Attachment{}),
	}))

	return conversation
}

func conversationPath(workspace *models.Workspace, conversation *models.Conversation) string {
	return "/w/" + workspace.Slug + "/conversations/" + conversation.ID.String()
}

func TestMembersReadAConversationWithItsContact(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)

	client.ActingAs(&user).Get(conversationPath(&workspace, &conversation)).
		AssertOK().
		AssertInertia("inboxes/Index").
		AssertProp("open.conversation.number", 1042).
		AssertProp("open.inbox.address", "support@acme.io").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("open.messages", 1).Count("members", 1).Etc() })

	stranger, theirs := tests.Member(client, models.Owner)
	client.ActingAs(&stranger).Get(conversationPath(&workspace, &conversation)).AssertNotFound()
	client.ActingAs(&stranger).PostJSON(conversationPath(&theirs, &conversation)+"/notes", map[string]any{"body": "peek"}).
		AssertNotFound()
}

func TestAReplyGoesOutThreadedAndWaitsOnTheCustomer(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)

	client.ActingAs(&user).WithHeader("Referer", path).PostJSON(path+"/replies", map[string]any{"body": "Fixed, here it is."}).
		AssertRedirect(path)

	message := firstMessage(client, &workspace)
	if message.Source != models.FromInbox || message.FromAddress != "support@acme.io" {
		t.Errorf("message = %s %s", message.Source, message.FromAddress)
	}
	sent := tests.FakeAWS(client).Sent()
	email := sent[len(sent)-1]
	signedReplyTo := regexp.MustCompile(`^support\+c1042-[a-z2-7]{8}@in\.acme\.io$`)
	if !slices.Equal(email.To, []string{"luca@northwind.it"}) || len(email.ReplyTo) != 1 || !signedReplyTo.MatchString(email.ReplyTo[0]) ||
		email.Subject != "Re: Wrong VAT number" || *email.Text != "Fixed, here it is.\n\nAcme Support" {
		t.Errorf("email = %+v", email)
	}
	if !slices.Contains(email.Headers, [2]string{"In-Reply-To", "<first@northwind.it>"}) {
		t.Errorf("headers = %v", email.Headers)
	}

	ctx := client.Context()
	conversation = must(model.Find[models.Conversation](ctx, conversation.ID))
	if conversation.Status != models.ConversationWaiting || *conversation.AssigneeID != user.ID || !conversation.LastFromUs {
		t.Errorf("conversation = %s %v %v", conversation.Status, conversation.AssigneeID, conversation.LastFromUs)
	}
	reply := must(model.Related[models.ConversationMessage](&conversation, "messages").WhereEq("kind", models.OutboundMessage).First(ctx))
	if *reply.MessageID != message.ID {
		t.Error("the reply isn't linked to its message")
	}
}

func TestNotesStayWithTheTeam(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)

	client.ActingAs(&user).WithHeader("Referer", path).PostJSON(path+"/notes", map[string]any{"body": "@Giulia the fix ships Thursday"}).
		AssertRedirect(path)

	ctx := client.Context()
	if count := must(model.Related[models.Message](&workspace, "messages").Count(ctx)); count != 0 {
		t.Errorf("messages sent = %d", count)
	}
	note := must(model.Related[models.ConversationMessage](&conversation, "messages").WhereEq("kind", models.NoteMessage).First(ctx))
	if *note.AuthorID != user.ID {
		t.Error("the note has no author")
	}
}

func TestStatusPriorityAndAssigneeChangeOneAtATime(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)
	ctx := client.Context()

	as.PutJSON(path, map[string]any{"priority": "high"}).AssertRedirect(path)
	as.PutJSON(path, map[string]any{"status": "closed", "assignee_id": user.ID}).AssertRedirect(path)
	changed := must(model.Find[models.Conversation](ctx, conversation.ID))
	if changed.Status != models.ConversationClosed || changed.Priority != models.HighPriority || *changed.AssigneeID != user.ID {
		t.Errorf("conversation = %s %s %v", changed.Status, changed.Priority, changed.AssigneeID)
	}

	outsider, _ := tests.Member(client, models.Owner)
	as.PutJSON(path, map[string]any{"assignee_id": outsider.ID}).AssertStatus(422)
	as.PutJSON(path, map[string]any{"unassign": true}).AssertRedirect(path)
	if must(model.Find[models.Conversation](ctx, conversation.ID)).AssigneeID != nil {
		t.Error("the conversation is still assigned")
	}
}

func TestTheTeamKeepsSavedReplies(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	path := "/w/" + workspace.Slug + "/saved-replies"
	as := client.ActingAs(&user).WithHeader("Referer", path)
	ctx := client.Context()

	as.PostJSON(path, map[string]any{"name": "refund", "body": "Hi {{contact.name}}, your refund is on its way."}).AssertRedirect(path)
	reply := must(model.Query[models.SavedReply]().First(ctx))
	as.PutJSON(path+"/"+reply.ID.String(), map[string]any{"name": "refund", "body": "Refunded."}).AssertRedirect(path)
	as.Get(path).AssertInertia("saved_replies/Index").AssertProp("saved_replies.0.body", "Refunded.")

	stranger, theirs := tests.Member(client, models.Owner)
	client.ActingAs(&stranger).DeleteJSON("/w/"+theirs.Slug+"/saved-replies/"+reply.ID.String(), nil).AssertNotFound()
	as.Delete(path + "/" + reply.ID.String()).AssertRedirect(path)
	if count := must(model.Query[models.SavedReply]().Count(ctx)); count != 0 {
		t.Errorf("saved replies = %d", count)
	}
}

func sentReply(client *laraveltest.Client, user *models.User, workspace *models.Workspace, conversation *models.Conversation) models.ConversationMessage {
	path := conversationPath(workspace, conversation)
	client.ActingAs(user).WithHeader("Referer", path).PostJSON(path+"/replies", map[string]any{"body": "Fixed, here it is."}).
		AssertRedirect(path)

	return must(model.Related[models.ConversationMessage](conversation, "messages").WhereEq("kind", models.OutboundMessage).
		OrderByDesc("created_at").First(client.Context()))
}

func eventFor(client *laraveltest.Client, message *models.Message, kind models.EventType, detail *string) {
	check(model.Create(client.Context(), &models.EmailEvent{
		WorkspaceID: message.WorkspaceID, Region: message.Region, MessageID: &message.ID, Stream: models.TransactionalStream,
		EventType: kind, Recipient: "luca@northwind.it", SesMessageID: *message.SesMessageID, Detail: detail,
		Payload: db.NewJSON(json.RawMessage(`{}`)), OccurredAt: date.Now(client.Context()), ReceivedAt: date.Now(client.Context()),
	}))
}

func TestRepliesShowWhetherTheyWentOut(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	reply := sentReply(client, &user, &workspace, &conversation)
	message := must(model.Find[models.Message](client.Context(), *reply.MessageID))
	as := client.ActingAs(&user)
	path := conversationPath(&workspace, &conversation)
	status := "open.deliveries." + reply.ID.String() + ".status"

	as.Get(path).AssertProp(status, "sent")

	eventFor(client, &message, models.DeliveryEvent, nil)
	as.Get(path).AssertProp(status, "delivered")

	eventFor(client, &message, models.BounceEvent, new("Mailbox does not exist"))
	as.Get(path).
		AssertProp(status, "failed").
		AssertProp("open.deliveries."+reply.ID.String()+".detail", "Mailbox does not exist")
}

func TestAReplyThatFailedCanBeSentAgain(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	reply := sentReply(client, &user, &workspace, &conversation)
	ctx := client.Context()
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)
	sentBefore := len(tests.FakeAWS(client).Sent())

	as.PostJSON(path+"/retries", map[string]any{"message_id": reply.ID}).AssertInvalid("message_id")

	failed := must(model.Find[models.Message](ctx, *reply.MessageID))
	check(model.Update(ctx, &failed, db.Values{"state": models.Rejected, "state_reason": "send_failed"}))
	as.Get(path).AssertProp("open.deliveries."+reply.ID.String()+".status", "failed")

	as.PostJSON(path+"/retries", map[string]any{"message_id": reply.ID}).AssertRedirect(path)
	retried := must(model.Find[models.ConversationMessage](ctx, reply.ID))
	if *retried.MessageID == failed.ID {
		t.Fatal("the reply still points at the failed message")
	}
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != sentBefore+1 || *sent[len(sent)-1].Text != reply.Text {
		t.Errorf("sent %d emails, last = %+v", len(sent)-sentBefore, sent[len(sent)-1])
	}
	as.Get(path).AssertProp("open.deliveries."+reply.ID.String()+".status", "sent")
	if count := must(model.Related[models.ConversationMessage](&conversation, "messages").WhereEq("kind", models.OutboundMessage).Count(ctx)); count != 1 {
		t.Errorf("outbound messages = %d, want the one reply", count)
	}
}

func TestRepliesComeBackThroughTheSubDomainUntilTheDomainsMxIsInPlace(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	ctx := client.Context()
	inbox := must(model.Find[models.Inbox](ctx, conversation.InboxID))
	domain := must(model.Find[models.Identity](ctx, inbox.IdentityID))
	check(actions.ReceiveDirectly(ctx, &domain))
	replyTo := func() string {
		sentReply(client, &user, &workspace, &conversation)
		sent := tests.FakeAWS(client).Sent()

		return sent[len(sent)-1].ReplyTo[0]
	}

	if address := replyTo(); !strings.HasSuffix(address, "@in.acme.io") {
		t.Errorf("reply-to before the MX is in place = %s", address)
	}

	must(model.Related[models.DnsRecord](&domain, "dns_records").WhereEq("purpose", dns.InboundMx).
		Update(ctx, db.Values{"status": models.RecordVerified}))
	if address := replyTo(); !strings.HasSuffix(address, "@acme.io") || strings.HasSuffix(address, "@in.acme.io") {
		t.Errorf("reply-to once the MX is in place = %s", address)
	}
}

func TestClosingAConversationTellsTheCustomer(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)
	ctx := client.Context()
	fake := tests.FakeAWS(client)

	as.PutJSON(path, map[string]any{"status": "closed"}).AssertRedirect(path)
	if sent := len(fake.Sent()); sent != 0 {
		t.Errorf("an inbox without a closing email sent %d emails", sent)
	}
	as.PutJSON(path, map[string]any{"status": "open"}).AssertRedirect(path)

	must(model.Query[models.Inbox]().WhereEq("id", conversation.InboxID).
		Update(ctx, db.Values{"close_email": true, "close_email_text": "Ticket #{{conversation.number}} is closed. Just reply if you need more."}))
	as.PutJSON(path, map[string]any{"status": "closed"}).AssertRedirect(path)
	as.PutJSON(path, map[string]any{"status": "closed"}).AssertRedirect(path)

	sent := fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("closing sent %d emails", len(sent))
	}
	email := sent[0]
	if !slices.Equal(email.To, []string{"luca@northwind.it"}) || *email.Text != "Ticket #1042 is closed. Just reply if you need more." ||
		!slices.Contains(email.Headers, [2]string{"Auto-Submitted", "auto-replied"}) {
		t.Errorf("email = %+v", email)
	}
	if status := must(model.Find[models.Conversation](ctx, conversation.ID)).Status; status != models.ConversationClosed {
		t.Errorf("status after the closing email = %s", status)
	}
}

func TestOpeningAConversationMarksItRead(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	ctx := client.Context()
	check(model.Update(ctx, &conversation, db.Values{"unread": true}))
	path := conversationPath(&workspace, &conversation)
	as := client.ActingAs(&user).WithHeader("Referer", path)

	as.Get(path).AssertOK().AssertProp("open.conversation.unread", false)
	if must(model.Find[models.Conversation](ctx, conversation.ID)).Unread {
		t.Error("opening it left the conversation unread")
	}

	as.PutJSON(path, map[string]any{"unread": true}).AssertRedirect(inboxesPath(&workspace) + "?inbox=" + conversation.InboxID.String())
	if !must(model.Find[models.Conversation](ctx, conversation.ID)).Unread {
		t.Error("marking it unread didn't stick")
	}
}

func TestSendAndCloseClosesWithoutAClosingEmail(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	sentBefore := len(tests.FakeAWS(client).Sent())

	client.ActingAs(&user).WithHeader("Referer", path).
		PostJSON(path+"/replies", map[string]any{"body": "Fixed, here it is.", "close": true}).
		AssertRedirect(path)

	if status := must(model.Find[models.Conversation](client.Context(), conversation.ID)).Status; status != models.ConversationClosed {
		t.Errorf("status = %s", status)
	}
	if sent := len(tests.FakeAWS(client).Sent()) - sentBefore; sent != 1 {
		t.Errorf("sent %d emails, want just the reply", sent)
	}
}

func TestTheCommandMenuSuggestsWhatIsWaiting(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.CampaignManager)
	conversation := vatConversation(client, &workspace)
	check(model.Update(client.Context(), &conversation, db.Values{"assignee_id": nil}))
	as := client.ActingAs(&user)
	path := "/w/" + workspace.Slug + "/command-menu"

	as.Get(path).AssertOK().
		AssertJSONPath("unassigned.ids.0", conversation.ID.String()).
		AssertJSONPath("unanswered.number", 1042)

	as.Get(path+"?q=%231042").AssertOK().AssertJSONPath("conversations.0.name", "Wrong VAT number")
	as.Get(path+"?q=VAT").AssertOK().AssertJSONPath("conversations.0.number", 1042)
}
