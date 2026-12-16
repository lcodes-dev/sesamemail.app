package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/tests"
	"app/workflows"
)

// receivingInbox is a Support inbox at acme.io, with acme.io receiving through in.acme.io.
func receivingInbox(client *laraveltest.Client, workspace *models.Workspace) models.Inbox {
	ctx := client.Context()
	domain := tests.VerifiedDomain(client, workspace, "acme.io")
	region := must(model.Find[models.ConnectionRegion](ctx, domain.ConnectionRegionID))
	subDomain := tests.Identity(client, &region, models.DomainIdentity, "in.acme.io")
	check(model.Update(ctx, &subDomain, db.Values{"receiving": true, "status": models.IdentityVerified}))
	workflowtest.Start(client, workflows.EnableReceiving{IdentityID: subDomain.ID}).AssertCompleted()

	inbox := models.Inbox{WorkspaceID: workspace.ID, IdentityID: domain.ID, Name: "Support", LocalPart: "support", Forwarded: true, Kind: models.SupportInbox}
	check(model.Create(ctx, &inbox))

	return inbox
}

func rawEmail(from, subject, extraHeaders string) string {
	return fmt.Sprintf("From: Jane Doe <%s>\r\nTo: support@acme.io\r\nSubject: %s\r\nMessage-ID: <%s@example.com>\r\n%sContent-Type: text/plain\r\n\r\nHello there\r\n",
		from, subject, subject, extraHeaders)
}

func drops(client *laraveltest.Client, reason string) int64 {
	counts := must(db.Select[int64](client.Context(), `select count from ingest_drops where reason = ?`, reason))
	if len(counts) == 0 {
		return 0
	}

	return counts[0]
}

func conversations(client *laraveltest.Client) []models.Conversation {
	return must(model.Query[models.Conversation]().OrderBy("number").Get(client.Context()))
}

func TestOwnersSetUpReceivingForAVerifiedDomain(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")

	client.ActingAs(&user).Post("/w/"+workspace.Slug+"/identities/"+domain.ID.String()+"/receiving", nil).AssertRedirect("/w/" + workspace.Slug + "/identities")

	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	if !subDomain.Receiving {
		t.Error("the sub-domain isn't marked as receiving")
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == subDomain.ID })
	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == subDomain.ID })
}

func TestOnlyVerifiedDomainsReceiveEmail(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"status": models.IdentityVerifying}))

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities/"+domain.ID.String()+"/receiving", nil).
		AssertInvalid("identity")
}

func TestEnablingReceivingWiresTheRegionAndAddsARule(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)

	region := must(workspace.Regions().First(client.Context()))
	if region.ReceivingStatus == nil || *region.ReceivingStatus != models.WiringReady || *region.InboundRuleSet != "sesame" {
		t.Fatalf("region = %v %v", region.ReceivingStatus, region.InboundRuleSet)
	}
	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	rule, ok := tests.FakeAWS(client).ReceiptRule("eu-west-1", workflows.RuleName(&subDomain))
	if !ok || !slices.Equal(rule.Recipients, []string{"in.acme.io"}) || rule.Prefix != workspace.ID.String()+"/" {
		t.Errorf("rule = %+v", rule)
	}

	connection := must(model.Find[models.AwsConnection](client.Context(), region.AwsConnectionID))
	var labels []string
	for _, step := range stepLog(client, connection.Subject()) {
		labels = append(labels, step.Label)
	}
	if !slices.Contains(labels, "sns:Subscribe sesame-inbound → sesame-inbound · eu-west-1") || !slices.Contains(labels, "ses:SetActiveReceiptRuleSet · eu-west-1") {
		t.Errorf("the setup log doesn't show receiving: %q", labels)
	}
}

func TestAnAccountsOwnActiveRuleSetIsKept(t *testing.T) {
	client := tests.New(t)
	tests.FakeAWS(client).WithActiveRuleSet("eu-west-1", "existing")
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)

	region := must(workspace.Regions().First(client.Context()))
	if *region.InboundRuleSet != "existing" {
		t.Errorf("rule set = %s", *region.InboundRuleSet)
	}
}

func TestReceivedEmailOpensAConversation(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)

	if !tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("Jane@Example.com", "Help", "")) {
		t.Fatal("SES didn't receive the email")
	}
	check(client.Tick("ses.inbound"))

	ctx := client.Context()
	conversation := must(model.Query[models.Conversation]().WhereEq("inbox_id", inbox.ID).First(ctx))
	if conversation.Number != 1 || conversation.Subject != "Help" || conversation.Status != models.ConversationOpen ||
		conversation.CustomerEmail != "jane@example.com" || !conversation.Unread {
		t.Errorf("conversation = %+v", conversation)
	}
	contact := must(model.Find[models.Contact](ctx, *conversation.ContactID))
	if contact.Name == nil || *contact.Name != "Jane Doe" {
		t.Errorf("contact name = %v", contact.Name)
	}
	message := must(model.Query[models.ConversationMessage]().WhereEq("conversation_id", conversation.ID).First(ctx))
	if strings.TrimSpace(message.Text) != "Hello there" || message.Verdicts.V.Spam {
		t.Errorf("message = %q %+v", message.Text, message.Verdicts.V)
	}
	if must(model.Find[models.Inbox](ctx, inbox.ID)).LastEmailAt == nil {
		t.Error("the inbox's last email wasn't recorded")
	}
}

func TestRepliesJoinTheirConversationAndReopenIt(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	check(client.Tick("ses.inbound"))
	conversation := conversations(client)[0]
	check(model.Update(client.Context(), &conversation, db.Values{"status": models.ConversationClosed, "unread": false}))

	fake.ReceiveEmail("eu-west-1", "support+c1@in.acme.io", rawEmail("jane@example.com", "Re", ""))
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Again", "In-Reply-To: <Help@example.com>\r\n"))
	check(client.Tick("ses.inbound"))

	if count := len(conversations(client)); count != 1 {
		t.Fatalf("conversations = %d", count)
	}
	if count := must(model.Query[models.ConversationMessage]().Count(client.Context())); count != 3 {
		t.Errorf("messages = %d", count)
	}
	if reopened := conversations(client)[0]; reopened.Status != models.ConversationOpen || !reopened.Unread {
		t.Errorf("status = %s, unread = %v", reopened.Status, reopened.Unread)
	}
}

func TestSpamIsKeptApartAndVirusesAreDropped(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("a@example.com", "Spam", "X-Fake-Spam: yes\r\n"))
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("b@example.com", "Virus", "X-Fake-Virus: yes\r\n"))
	fake.ReceiveEmail("eu-west-1", "nobody@in.acme.io", rawEmail("c@example.com", "Lost", ""))
	check(client.Tick("ses.inbound"))

	stored := conversations(client)
	if len(stored) != 1 || stored[0].Status != models.ConversationSpam {
		t.Errorf("conversations = %+v", stored)
	}
	if drops(client, "inbound_virus") != 1 || drops(client, "inbound_unknown_address") != 1 {
		t.Errorf("drops = %d virus, %d unknown", drops(client, "inbound_virus"), drops(client, "inbound_unknown_address"))
	}
}

func TestAForwardingConfirmationIsCapturedForTheOwner(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	confirmation := "From: Gmail Team <forwarding-noreply@google.com>\r\nTo: support@in.acme.io\r\nSubject: (#482913771) Gmail Forwarding Confirmation\r\nContent-Type: text/plain\r\n\r\nTo allow forwarding, click https://mail.google.com/mail/vf-abc\r\n"

	tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", confirmation)
	check(client.Tick("ses.inbound"))

	inbox = must(model.Find[models.Inbox](client.Context(), inbox.ID))
	if inbox.ForwardCode == nil || *inbox.ForwardCode != "482913771" ||
		inbox.ForwardLink == nil || *inbox.ForwardLink != "https://mail.google.com/mail/vf-abc" {
		t.Errorf("forward = %v %v", inbox.ForwardCode, inbox.ForwardLink)
	}
	if len(conversations(client)) != 0 {
		t.Error("the confirmation opened a conversation")
	}
}

func TestANewConversationGetsOneAutomaticReplyAnHourAndRobotsNone(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	check(model.Update(client.Context(), &inbox, db.Values{
		"auto_reply": true, "auto_reply_text": "Thanks, we got it. Your ticket is #{{conversation.number}}.",
	}))
	fake := tests.FakeAWS(client)

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Away", "Auto-Submitted: auto-replied\r\n"))
	check(client.Tick("ses.inbound"))
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Another", ""))
	check(client.Tick("ses.inbound"))

	sent := fake.Sent()
	if len(sent) != 1 || *sent[0].Text != "Thanks, we got it. Your ticket is #1." ||
		!slices.Contains(sent[0].Headers, [2]string{"Auto-Submitted", "auto-replied"}) {
		t.Fatalf("sent = %+v", sent)
	}
	if first := conversations(client)[0]; first.Status != models.ConversationOpen {
		t.Errorf("status = %s, the team still owes an answer", first.Status)
	}
}

func TestAnEmailThatFailsIsLeftForRedeliveryWhileTheRestAreStored(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "First", ""))
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("john@example.com", "Second", ""))
	fake.FailNext("s3:GetObject", 1)

	check(client.Tick("ses.inbound"))

	if stored := conversations(client); len(stored) != 1 || stored[0].Subject != "Second" {
		t.Fatalf("conversations = %+v", stored)
	}

	client.Travel(2 * time.Minute)
	check(client.Tick("ses.inbound"))

	if stored := conversations(client); len(stored) != 2 {
		t.Errorf("conversations after redelivery = %d", len(stored))
	}
}

func TestAnInboundQueueSesameCannotReadDegradesTheConnection(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	receivingInbox(client, &workspace)
	tests.FakeAWS(client).Deny("sqs:ReceiveMessage")

	check(client.Tick("ses.inbound"))

	if connection := must(models.ConnectionOf(client.Context(), &workspace)); connection.Status != models.ConnectionDegraded {
		t.Errorf("status = %s", connection.Status)
	}
}

func TestAGuessedReplyAddressFromAStrangerOpensANewConversation(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	check(client.Tick("ses.inbound"))
	signed := must(models.SignedConversationToken(client.Context(), &inbox, 1))

	fake.ReceiveEmail("eu-west-1", "support+c1@in.acme.io", rawEmail("mallory@example.com", "Guessed", ""))
	fake.ReceiveEmail("eu-west-1", "support+c1-aaaaaaaa@in.acme.io", rawEmail("mallory@example.com", "Forged", ""))
	fake.ReceiveEmail("eu-west-1", "support+c1@in.acme.io", rawEmail("jane@example.com", "Old token", ""))
	fake.ReceiveEmail("eu-west-1", "support+"+signed.Tag()+"@in.acme.io", rawEmail("colleague@example.com", "Signed", ""))
	check(client.Tick("ses.inbound"))

	var subjects []string
	for _, conversation := range conversations(client) {
		subjects = append(subjects, conversation.Subject)
	}
	if !slices.Equal(subjects, []string{"Help", "Guessed", "Forged"}) {
		t.Errorf("conversations = %q", subjects)
	}
	if count := must(model.Query[models.ConversationMessage]().WhereEq("conversation_id", conversations(client)[0].ID).Count(client.Context())); count != 3 {
		t.Errorf("messages in the first conversation = %d", count)
	}
}

func TestOnlyARealProviderConfirmationIsTakenForOne(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	spoofed := "From: Gmail Team <forwarding-noreply@google.com>\r\nTo: support@in.acme.io\r\nX-Fake-Dmarc-Fail: yes\r\nSubject: (#111111111) Gmail Forwarding Confirmation\r\nContent-Type: text/plain\r\n\r\nClick https://evil.example/vf\r\n"
	customer := "From: Ann <ann@outlook.com>\r\nTo: support@in.acme.io\r\nSubject: Please confirm my order\r\nContent-Type: text/plain\r\n\r\nOrder 12345678, thanks\r\n"

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", spoofed)
	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", customer)
	check(client.Tick("ses.inbound"))

	inbox = must(model.Find[models.Inbox](client.Context(), inbox.ID))
	if inbox.ForwardCode != nil || inbox.ForwardLink != nil {
		t.Errorf("forward = %v %v", inbox.ForwardCode, inbox.ForwardLink)
	}
	if count := len(conversations(client)); count != 2 {
		t.Errorf("conversations = %d; want both stored", count)
	}
}

func TestSendersThatFailDMARCGetNoAutomaticReply(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	check(model.Update(client.Context(), &inbox, db.Values{"auto_reply": true, "auto_reply_text": "Thanks."}))
	fake := tests.FakeAWS(client)

	fake.ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("victim@example.com", "Help", "X-Fake-Dmarc-Fail: yes\r\n"))
	check(client.Tick("ses.inbound"))

	if sent := fake.Sent(); len(sent) != 0 {
		t.Errorf("sent = %+v; want no reply to a forged sender", sent)
	}
	if len(conversations(client)) != 1 {
		t.Error("the email wasn't stored")
	}
}

func TestDeletingTheLastInboxOfADomainStopsReceivingItsEmail(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	support := receivingInbox(client, &workspace)
	sales := models.Inbox{WorkspaceID: workspace.ID, IdentityID: support.IdentityID, Name: "Sales", LocalPart: "sales", Kind: models.SupportInbox}
	check(model.Create(client.Context(), &sales))
	subDomain := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").First(client.Context()))
	fake := tests.FakeAWS(client)
	as := client.ActingAs(&user)

	as.DeleteJSON(inboxPath(&workspace, &sales), nil).AssertRedirect(inboxesPath(&workspace))
	if _, ok := fake.ReceiptRule("eu-west-1", workflows.RuleName(&subDomain)); !ok {
		t.Fatal("the rule went while support@ still receives")
	}

	as.DeleteJSON(inboxPath(&workspace, &support), nil).AssertRedirect(inboxesPath(&workspace))
	if _, ok := fake.ReceiptRule("eu-west-1", workflows.RuleName(&subDomain)); ok {
		t.Error("the rule is still there")
	}
}
