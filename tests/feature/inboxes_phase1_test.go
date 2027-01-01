package feature_test

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

func draftCount(client *laraveltest.Client) int {
	return must(model.Query[models.ConversationDraft]().Count(client.Context()))
}

func TestSharedDraftsAreSavedInTheListAndDeletedOnReply(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	other := tests.MemberOf(client, &workspace, models.Member)
	conversation := vatConversation(client, &workspace)
	path := conversationPath(&workspace, &conversation)
	ctx := client.Context()

	stranger, theirs := tests.Member(client, models.Owner)
	client.ActingAs(&stranger).PutJSON("/w/"+theirs.Slug+"/conversations/"+conversation.ID.String()+"/draft", map[string]any{"body": "ignore"}).AssertNotFound()
	client.ActingAs(&user).PutJSON(path+"/draft", map[string]any{"body": "Hi Luca, checking now."}).
		AssertOK().
		AssertJSONPath("draft.body", "Hi Luca, checking now.").
		AssertJSONPath("draft.author_name", user.Name)
	if count := draftCount(client); count != 1 {
		t.Fatalf("drafts = %d, want 1", count)
	}

	client.ActingAs(&other).PutJSON(path+"/draft", map[string]any{"body": "Hi Luca, all fixed."}).
		AssertOK().
		AssertJSONPath("draft.author_name", other.Name)
	if count := draftCount(client); count != 1 {
		t.Fatalf("drafts after autosave = %d, want the same row", count)
	}
	if draft := must(model.Query[models.ConversationDraft]().First(ctx)); draft.AuthorID == nil || *draft.AuthorID != other.ID {
		t.Errorf("draft author = %v, want %s", draft.AuthorID, other.ID)
	}

	client.ActingAs(&other).Get(path).
		AssertOK().
		AssertProp("open.draft.body", "Hi Luca, all fixed.").
		AssertProp("open.draft.author_name", other.Name).
		AssertProp("open.draft.source", "user")

	client.ActingAs(&other).Get(inboxesPath(&workspace)).
		AssertOK().
		AssertProp("counts.drafts", 1).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("conversations.data", func(row *webtest.JSON) {
				row.Equals("draft_preview", "Hi Luca, all fixed.")
				row.Equals("draft_author", strings.Fields(other.Name)[0])
				row.Etc()
			}).Etc()
		})

	client.ActingAs(&other).Get(inboxesPath(&workspace) + "?view=drafts").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("conversations.data", 1).First("conversations.data", func(row *webtest.JSON) {
				row.Equals("number", 1042).Etc()
			}).Etc()
		})

	client.ActingAs(&other).PutJSON(path+"/draft", map[string]any{"body": ""}).AssertOK().AssertJSONPath("draft", nil)
	if count := draftCount(client); count != 0 {
		t.Fatalf("drafts after clearing = %d, want 0", count)
	}

	client.ActingAs(&other).PutJSON(path+"/draft", map[string]any{"body": "Draft again."}).AssertOK()
	client.ActingAs(&other).DeleteJSON(path+"/draft", nil).AssertOK().AssertJSONPath("draft", nil)
	if count := draftCount(client); count != 0 {
		t.Fatalf("drafts after discard = %d, want 0", count)
	}

	client.ActingAs(&other).PutJSON(path+"/draft", map[string]any{"body": "Will be sent."}).AssertOK()
	client.ActingAs(&other).WithHeader("Referer", path).PostJSON(path+"/replies", map[string]any{"body": "Fixed, here it is."}).
		AssertRedirect(path)
	if count := draftCount(client); count != 0 {
		t.Errorf("drafts after reply = %d, want 0", count)
	}
}

func TestDraftsViewLeavesOutSpam(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	live := openConversation(client, &inbox, 1, models.ConversationOpen)
	spam := openConversation(client, &inbox, 2, models.ConversationSpam)
	ctx := client.Context()
	check(model.Create(ctx, &models.ConversationDraft{
		ConversationID: live.ID, WorkspaceID: workspace.ID, AuthorID: &user.ID, Source: "user", Body: "Live draft",
	}))
	check(model.Create(ctx, &models.ConversationDraft{
		ConversationID: spam.ID, WorkspaceID: workspace.ID, AuthorID: &user.ID, Source: "user", Body: "Spam draft",
	}))

	client.ActingAs(&user).Get(inboxesPath(&workspace)+"?view=drafts").
		AssertOK().
		AssertProp("counts.drafts", 1).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("conversations.data", 1).First("conversations.data", func(row *webtest.JSON) {
				row.Equals("number", 1).Equals("draft_preview", "Live draft").Etc()
			}).Etc()
		})
}

func TestComposingANewEmailStartsAConversationAndThreadsTheReply(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	check(model.Update(client.Context(), &inbox, db.Values{"signature": new("Acme Support")}))
	as := client.ActingAs(&user)
	path := "/w/" + workspace.Slug + "/conversations"
	ctx := client.Context()

	as.PostJSON(path, map[string]any{
		"inbox_id": inbox.ID, "to": "Jane@Example.com", "subject": "Your order", "body": "Hello Jane.",
	}).AssertRedirectContains(path + "/")

	conversation := must(model.Query[models.Conversation]().WhereEq("inbox_id", inbox.ID).First(ctx))
	if conversation.Number != 1 || conversation.CustomerEmail != "jane@example.com" || conversation.Status != models.ConversationWaiting ||
		!conversation.LastFromUs || conversation.Unread || conversation.ContactID == nil || conversation.Preview != "Hello Jane." {
		t.Errorf("conversation = %+v", conversation)
	}
	contact := must(model.Find[models.Contact](ctx, *conversation.ContactID))
	if contact.Email != "jane@example.com" {
		t.Errorf("contact = %+v", contact)
	}
	message := must(model.Query[models.ConversationMessage]().WhereEq("conversation_id", conversation.ID).First(ctx))
	if message.Kind != models.OutboundMessage || message.AuthorID == nil || *message.AuthorID != user.ID ||
		message.FromEmail != "support@acme.io" || !slices.Equal(message.ToAddresses.V, []string{"jane@example.com"}) {
		t.Errorf("message = %+v", message)
	}
	if message.MessageID == nil {
		t.Fatal("the outbound message isn't linked to its send")
	}
	sent := tests.FakeAWS(client).Sent()
	if len(sent) != 1 {
		t.Fatalf("sent = %d emails, want 1", len(sent))
	}
	email := sent[0]
	signedReplyTo := regexp.MustCompile(`^support\+c1-[a-z2-7]{8}@in\.acme\.io$`)
	if !slices.Equal(email.To, []string{"jane@example.com"}) || len(email.ReplyTo) != 1 || !signedReplyTo.MatchString(email.ReplyTo[0]) ||
		email.Subject != "Your order" || *email.Text != "Hello Jane.\n\nAcme Support" {
		t.Errorf("email = %+v", email)
	}

	tests.FakeAWS(client).ReceiveEmail("eu-west-1", email.ReplyTo[0], rawEmail("jane@example.com", "Re: Your order", ""))
	deliverInbound(client)
	if count := len(conversations(client)); count != 1 {
		t.Errorf("conversations = %d, want the reply to join the first", count)
	}
	if count := must(model.Related[models.ConversationMessage](&conversation, "messages").Count(ctx)); count != 2 {
		t.Errorf("messages = %d, want the composed email and the reply", count)
	}

	as.PostJSON(path, map[string]any{"inbox_id": inbox.ID, "to": "jane@example.com", "subject": "No body"}).
		AssertInvalid("body")
	as.Upload(path, url.Values{
		"inbox_id": {inbox.ID.String()}, "to": {"jane@example.com"}, "subject": {"With file"}, "body": {""},
	}, file("note.txt", "hello")).AssertRedirectContains(path + "/")
	withFile := must(model.Query[models.ConversationMessage]().WhereEq("subject", "With file").First(ctx))
	if len(withFile.Attachments.V) != 1 || withFile.Attachments.V[0].Filename != "note.txt" {
		t.Errorf("attachments = %+v", withFile.Attachments.V)
	}

	stranger, theirs := tests.Member(client, models.Owner)
	client.ActingAs(&stranger).PostJSON("/w/"+theirs.Slug+"/conversations", map[string]any{
		"inbox_id": inbox.ID, "to": "jane@example.com", "subject": "Wrong workspace", "body": "Hi",
	}).AssertInvalid("inbox_id")
}

func TestBlockedSendersAreRefusedAndCounted(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	ctx := client.Context()
	fake := tests.FakeAWS(client)
	rule := must(models.UpsertSenderRule(ctx, workspace.ID, "spam.example", models.RuleBlock, new("noise"), user.ID))

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("bot@spam.example", "Junk", ""))
	deliverInbound(client)

	if stored := conversations(client); len(stored) != 0 {
		t.Errorf("conversations = %+v, want the blocked email refused", stored)
	}
	if drops(client, "inbound_blocked_sender") != 1 {
		t.Errorf("blocked drops = %d, want 1", drops(client, "inbound_blocked_sender"))
	}
	rule = must(model.Find[models.SenderRule](ctx, rule.ID))
	if rule.Hits != 1 || rule.LastHitAt == nil {
		t.Errorf("rule = %+v, want one hit", rule)
	}

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	deliverInbound(client)
	conversation := conversations(client)[0]
	check(model.Update(ctx, &conversation, db.Values{"status": models.ConversationClosed}))
	must(models.UpsertSenderRule(ctx, workspace.ID, "jane@example.com", models.RuleBlock, nil, user.ID))

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Re", "In-Reply-To: <Help@example.com>\r\n"))
	deliverInbound(client)
	if status := must(model.Find[models.Conversation](ctx, conversation.ID)).Status; status != models.ConversationClosed {
		t.Errorf("status = %s, want the blocked reply not to reopen it", status)
	}
	if count := must(model.Related[models.ConversationMessage](&conversation, "messages").Count(ctx)); count != 1 {
		t.Errorf("messages = %d, want the blocked reply not stored", count)
	}
	if hits := must(models.MatchSenderRule(ctx, workspace.ID, "jane@example.com")).Hits; hits != 1 {
		t.Errorf("jane rule hits = %d, want 1", hits)
	}
}

func TestAllowedSendersOverrideSESSpamVerdict(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	ctx := client.Context()
	rule := must(models.UpsertSenderRule(ctx, workspace.ID, "jane@example.com", models.RuleAllow, nil, user.ID))

	tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", "X-Fake-Spam: yes\r\n"))
	deliverInbound(client)

	stored := conversations(client)
	if len(stored) != 1 || stored[0].Status != models.ConversationOpen {
		t.Fatalf("conversations = %+v, want the allowed sender in the inbox", stored)
	}
	message := must(model.Query[models.ConversationMessage]().WhereEq("conversation_id", stored[0].ID).First(ctx))
	if message.Verdicts.V.Spam {
		t.Error("the allowed sender's message still carries the spam verdict")
	}
	rule = must(model.Find[models.SenderRule](ctx, rule.ID))
	if rule.Hits != 1 || rule.LastHitAt == nil {
		t.Errorf("rule = %+v, want one hit", rule)
	}
}

func TestSenderRulesCRUDAndOwnDomainProtection(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	conversation := openConversation(client, &inbox, 1, models.ConversationOpen)
	path := "/w/" + workspace.Slug + "/sender-rules"
	as := client.ActingAs(&user).WithHeader("Referer", path)
	ctx := client.Context()

	as.PostJSON(path, map[string]any{"pattern": "Alice@Example.com", "kind": "block", "reason": "Spam"}).AssertRedirect(path)
	as.PostJSON(path, map[string]any{"pattern": "example.org", "kind": "allow"}).AssertRedirect(path)
	rules := must(model.Related[models.SenderRule](&workspace, "sender_rules").Get(ctx))
	byPattern := make(map[string]models.SenderRule, len(rules))
	for _, rule := range rules {
		byPattern[rule.Pattern] = rule
	}
	allowed, blocked := byPattern["@example.org"], byPattern["alice@example.com"]
	if len(rules) != 2 || allowed.Kind != models.RuleAllow || blocked.Kind != models.RuleBlock ||
		blocked.Reason == nil || *blocked.Reason != "Spam" || blocked.CreatedBy == nil || *blocked.CreatedBy != user.ID {
		t.Errorf("rules = %+v", rules)
	}

	as.PostJSON(path, map[string]any{"pattern": "alice@example.com", "kind": "allow"}).AssertRedirect(path)
	if count := must(model.Related[models.SenderRule](&workspace, "sender_rules").Count(ctx)); count != 2 {
		t.Errorf("rules after upsert = %d, want 2", count)
	}
	updated := must(models.MatchSenderRule(ctx, workspace.ID, "alice@example.com"))
	if updated.Kind != models.RuleAllow || updated.Reason != nil {
		t.Errorf("updated rule = %+v", updated)
	}

	as.PostJSON(path, map[string]any{"pattern": "not an email", "kind": "block"}).AssertInvalid("pattern")
	as.PostJSON(path, map[string]any{"pattern": "acme.io", "kind": "block"}).AssertInvalid("pattern")
	as.PostJSON(path, map[string]any{"pattern": "alice@acme.io", "kind": "block"}).AssertInvalid("pattern")
	as.PostJSON(path, map[string]any{"pattern": "@acme.io", "kind": "allow"}).AssertRedirect(path)

	as.PostJSON(path, map[string]any{
		"pattern": "jane@example.com", "kind": "block", "conversation_id": conversation.ID,
	}).AssertRedirect(path)
	if status := must(model.Find[models.Conversation](ctx, conversation.ID)).Status; status != models.ConversationSpam {
		t.Errorf("conversation status = %s, want spam", status)
	}

	as.Get(path).AssertOK().AssertInertia("sender_rules/Index").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("sender_rules", 4).Etc()
	})
	rule := must(models.MatchSenderRule(ctx, workspace.ID, "jane@example.com"))
	as.DeleteJSON(path+"/"+rule.ID.String(), nil).AssertRedirect(path)
	if count := must(model.Related[models.SenderRule](&workspace, "sender_rules").Count(ctx)); count != 3 {
		t.Errorf("rules after delete = %d, want 3", count)
	}
	stranger, theirs := tests.Member(client, models.Owner)
	client.ActingAs(&stranger).DeleteJSON("/w/"+theirs.Slug+"/sender-rules/"+rule.ID.String(), nil).AssertNotFound()
}

func TestNotSpamMovesTheConversationAndAllowsTheSender(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, true)
	spam := openConversation(client, &inbox, 1, models.ConversationSpam)
	path := conversationPath(&workspace, &spam)
	as := client.ActingAs(&user).WithHeader("Referer", path)

	as.PutJSON(path, map[string]any{"status": "open", "allow_sender": true}).
		AssertRedirect(path).
		AssertFlash("toast", "Moved to inbox and allowed jane@example.com.")

	if status := must(model.Find[models.Conversation](client.Context(), spam.ID)).Status; status != models.ConversationOpen {
		t.Errorf("status = %s, want open", status)
	}
	rule := must(models.MatchSenderRule(client.Context(), workspace.ID, "jane@example.com"))
	if rule == nil || rule.Kind != models.RuleAllow || rule.Pattern != "jane@example.com" {
		t.Errorf("rule = %+v, want an allow rule for the sender", rule)
	}

	own := openConversation(client, &inbox, 2, models.ConversationSpam)
	check(model.Update(client.Context(), &own, db.Values{"customer_email": "alice@acme.io"}))
	ownPath := conversationPath(&workspace, &own)
	client.ActingAs(&user).WithHeader("Referer", ownPath).
		PutJSON(ownPath, map[string]any{"status": "open", "allow_sender": true}).
		AssertRedirect(ownPath).
		AssertFlash("toast", "Moved to inbox and allowed alice@acme.io.")
	if rule := must(models.MatchSenderRule(client.Context(), workspace.ID, "alice@acme.io")); rule != nil {
		t.Errorf("rule = %+v, want no rule for our own domain", rule)
	}
}
