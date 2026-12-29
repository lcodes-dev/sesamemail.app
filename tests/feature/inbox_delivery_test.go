package feature_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/actions"
	"app/dns"
	"app/models"
	"app/tests"
	"app/workflows"
)

func changeDelivery(client *laraveltest.Client, user *models.User, workspace *models.Workspace, inbox *models.Inbox, mode string) *webtest.Response {
	return client.ActingAs(user).PutJSON(inboxPath(workspace, inbox)+"/delivery", map[string]any{"mode": mode})
}

func inboundMxOf(client *laraveltest.Client, domain *models.Identity) []models.DnsRecord {
	return must(model.Related[models.DnsRecord](domain, "dns_records").WhereEq("purpose", dns.InboundMx).Get(client.Context()))
}

func TestADomainCanReceiveDirectlyAndSwitchBack(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	ctx := client.Context()

	changeDelivery(client, &user, &workspace, &inbox, "direct").AssertRedirect(inboxPath(&workspace, &inbox))
	domain := must(model.Find[models.Identity](ctx, inbox.IdentityID))
	if !domain.ReceivesDirectly || must(model.Find[models.Inbox](ctx, inbox.ID)).Forwarded {
		t.Fatalf("receives directly = %v", domain.ReceivesDirectly)
	}
	mx := inboundMxOf(client, &domain)
	if len(mx) != 1 || mx[0].Host != "acme.io" || mx[0].Value != "inbound-smtp.eu-west-1.amazonaws.com" {
		t.Errorf("inbound MX = %+v", mx)
	}
	workflowtest.Start(client, workflows.EnableReceiving{IdentityID: domain.ID}).AssertCompleted()
	rule, ok := fake.ReceiptRule("eu-west-1", workflows.RuleName(&domain))
	if !ok || !slices.Equal(rule.Recipients, []string{"acme.io"}) {
		t.Fatalf("rule = %+v", rule)
	}

	if !fake.ReceiveEmail("eu-west-1", "support@acme.io", rawEmail("jane@example.com", "Direct", "")) {
		t.Fatal("SES didn't receive the email")
	}
	deliverInbound(client)
	if exists := must(model.Query[models.Conversation]().WhereEq("subject", "Direct").Exists(ctx)); !exists {
		t.Error("the email to the domain itself opened no conversation")
	}

	changeDelivery(client, &user, &workspace, &inbox, "forward").AssertRedirect(inboxPath(&workspace, &inbox))
	domain = must(model.Find[models.Identity](ctx, domain.ID))
	if domain.ReceivesDirectly || !must(model.Find[models.Inbox](ctx, inbox.ID)).Forwarded {
		t.Errorf("receives directly = %v after switching to a forward", domain.ReceivesDirectly)
	}
	if _, ok := fake.ReceiptRule("eu-west-1", workflows.RuleName(&domain)); ok {
		t.Error("the domain's own rule is still there")
	}
	if mx := inboundMxOf(client, &domain); len(mx) != 0 {
		t.Errorf("inbound MX = %+v", mx)
	}
}

func TestADomainThatAlreadyGetsEmailKeepsItsMailbox(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	tests.FakeAWS(client).Publish(dns.MX, "acme.io", "1 smtp.google.com")

	changeDelivery(client, &user, &workspace, &inbox, "direct").AssertInvalid("mode")
	if must(model.Find[models.Identity](client.Context(), inbox.IdentityID)).ReceivesDirectly {
		t.Error("the domain receives directly although Google handles its email")
	}
}

func TestAnInboxCanBeCreatedOnADomainThatReceivesDirectly(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")

	client.ActingAs(&user).PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Support", "local_part": "support", "identity_id": domain.ID, "forwarded": true, "direct": true, "auto_reply": false,
	}).AssertRedirectContains("/inboxes/")

	ctx := client.Context()
	if inbox := must(model.Query[models.Inbox]().First(ctx)); inbox.Forwarded {
		t.Error("an inbox on a directly receiving domain was marked forwarded")
	}
	if !must(model.Find[models.Identity](ctx, domain.ID)).ReceivesDirectly {
		t.Error("the domain doesn't receive directly")
	}
	if exists := must(model.Query[models.Identity]().WhereEq("name", "in.acme.io").Exists(ctx)); exists {
		t.Error("a direct domain got an in. sub-domain too")
	}
	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == domain.ID })
}

func TestSwitchingToAForwardWaitsForEmailToThePublicAddress(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := supportInbox(client, &workspace, false)
	first := openConversation(client, &inbox, 1, models.ConversationOpen)
	ctx := client.Context()
	email := func(to string) {
		check(model.Create(ctx, &models.ConversationMessage{
			ConversationID: first.ID, WorkspaceID: workspace.ID, Kind: models.InboundMessage,
			FromEmail: "jane@example.com", ToAddresses: db.NewJSON([]string{to}), CcAddresses: db.NewJSON([]string{}),
			Subject: "Hi", Text: "Hello", Attachments: db.NewJSON([]models.Attachment{}),
		}))
	}
	email("support@in.acme.io")

	changeDelivery(client, &user, &workspace, &inbox, "forward").AssertRedirect(inboxPath(&workspace, &inbox))
	if !must(model.Find[models.Inbox](ctx, inbox.ID)).Forwarded {
		t.Fatal("the inbox isn't forwarded")
	}
	as := client.ActingAs(&user)
	as.Get(inboxPath(&workspace, &inbox)).AssertProp("first_email", nil)

	email("support@acme.io")
	as.Get(inboxPath(&workspace, &inbox)).AssertProp("first_email.to_addresses.0", "support@acme.io")
}

func TestInboxesWaitForReceivingPermissions(t *testing.T) {
	client := onboardingClient(t)
	started := workflowtest.New(client)
	tests.FastControlPlane(client)
	httpclienttest.New(client)
	user, workspace, externalID := launch(client)
	postStack(client, stackRequest("Create", externalID))
	finish(client, started)
	connection := connectionOf(client, &workspace)
	check(model.Update(client.Context(), &connection, db.Values{"template_version": 2}))
	region := must(workspace.Regions().First(client.Context()))
	domain := tests.Identity(client, &region, models.DomainIdentity, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"status": models.IdentityVerified}))
	as := client.ActingAs(&user)

	if url := as.Get(inboxesPath(&workspace)).Prop[string]("update_permissions_url"); !strings.Contains(url, "/stacks/update/template?") {
		t.Errorf("update_permissions_url = %s", url)
	}
	as.PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Support", "local_part": "support", "identity_id": domain.ID, "forwarded": true, "auto_reply": false,
	}).AssertInvalid("identity_id")
	client.AssertDatabaseCount("inboxes", 0)
}

func TestInboxSettingsShowTheMxRecordUntilItIsInPlace(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	fake := tests.FakeAWS(client)
	settings := inboxPath(&workspace, &inbox) + "/edit"

	client.ActingAs(&user).Get(settings).AssertOK().
		AssertProp("direct", false).
		AssertProp("inbound_mx", nil).
		AssertProp("receiving.status", string(models.IdentityVerified))

	changeDelivery(client, &user, &workspace, &inbox, "direct").AssertRedirect(inboxPath(&workspace, &inbox))
	client.ActingAs(&user).Get(settings).AssertOK().
		AssertProp("direct", true).
		AssertProp("inbound_mx.host", "acme.io").
		AssertProp("inbound_mx.value", "inbound-smtp.eu-west-1.amazonaws.com").
		AssertProp("inbound_mx.status", string(models.RecordPending))

	fake.Publish(dns.MX, "acme.io", "10 inbound-smtp.eu-west-1.amazonaws.com")
	client.ActingAs(&user).Get(settings).AssertOK().AssertProp("inbound_mx.status", string(models.RecordVerified))
}

// directDomain is acme.io receiving through its own MX, with no inbox yet and in.acme.io in SES from another Sesame.
func directDomain(client *laraveltest.Client, workspace *models.Workspace) models.Identity {
	ctx := client.Context()
	domain := tests.VerifiedDomain(client, workspace, "acme.io")
	check(actions.ReceiveDirectly(ctx, &domain))
	workflowtest.Start(client, workflows.EnableReceiving{IdentityID: domain.ID}).AssertCompleted()
	must(tests.FakeAWS(client).CreateEmailIdentity(ctx, domain.Target(), "in.acme.io", ""))

	return domain
}

func TestAddressesShowADirectlyReceivingDomainAsReceiving(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := directDomain(client, &workspace)
	check(model.Update(client.Context(), &domain, db.Values{"imported": true}))
	page := "/w/" + workspace.Slug + "/identities"
	receiving := "receiving." + domain.ID.String()

	client.ActingAs(&user).Get(page).AssertOK().
		AssertProp(receiving+".status", string(models.IdentityVerifying)).
		AssertProp(receiving+".records.0.host", "acme.io")

	tests.FakeAWS(client).Publish(dns.MX, "acme.io", "10 inbound-smtp.eu-west-1.amazonaws.com")
	client.ActingAs(&user).Get(page).AssertOK().
		AssertProp(receiving+".name", "acme.io").
		AssertProp(receiving+".status", string(models.IdentityVerified))

	setUpReceiving(client, &user, &workspace, &domain).AssertInvalid("identity")
}

func TestADirectlyReceivingDomainCanStopReceiving(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	domain := directDomain(client, &workspace)

	client.ActingAs(&user).Delete("/w/" + workspace.Slug + "/identities/" + domain.ID.String() + "/receiving").
		AssertRedirect("/w/" + workspace.Slug + "/identities")

	if must(model.Find[models.Identity](client.Context(), domain.ID)).ReceivesDirectly {
		t.Error("the domain still receives directly")
	}
	if _, ok := tests.FakeAWS(client).ReceiptRule("eu-west-1", workflows.RuleName(&domain)); ok {
		t.Error("the receipt rule is still there")
	}
	if calls := tests.FakeAWS(client).CallsTo("ses:DeleteEmailIdentity"); calls != 0 {
		t.Errorf("DeleteEmailIdentity calls = %d; want none", calls)
	}
}

func TestANewInboxPutsADirectDomainsRuleBack(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	domain := tests.VerifiedDomain(client, &workspace, "acme.io")
	check(model.Update(client.Context(), &domain, db.Values{"receives_directly": true}))

	client.ActingAs(&user).PostJSON(inboxesPath(&workspace), map[string]any{
		"name": "Support", "local_part": "support", "identity_id": domain.ID, "forwarded": false, "auto_reply": false,
	}).AssertRedirectContains("/inboxes/")

	started.AssertStarted(func(w workflows.EnableReceiving) bool { return w.IdentityID == domain.ID })
}
