package feature_test

import (
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"
	"go.laravel.com/workflowtest"

	"app/aws"
	"app/database/factories"
	"app/dns"
	"app/models"
	"app/tests"
	"app/workflows"
)

// sendingMember is a member of a workspace that's set up to send from eu-west-1.
func sendingMember(client *laraveltest.Client, role models.Role) (models.User, models.Workspace, models.ConnectionRegion) {
	user, workspace := tests.Member(client, role)

	return user, workspace, tests.SendingRegion(client, &workspace, "eu-west-1")
}

func addedDomain(client *laraveltest.Client, region *models.ConnectionRegion, name string, status models.IdentityStatus) models.Identity {
	identity := tests.Identity(client, region, models.DomainIdentity, name)
	check(model.Update(client.Context(), &identity, db.Values{"status": status}))

	return identity
}

func firstIdentity(client *laraveltest.Client, workspace *models.Workspace) models.Identity {
	return must(model.Related[models.Identity](workspace, "identities").First(client.Context()))
}

func identityPath(workspace *models.Workspace, identity *models.Identity) string {
	return "/w/" + workspace.Slug + "/identities/" + identity.ID.String()
}

func TestDevelopersAddDomains(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, _ := sendingMember(client, models.Developer)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "Acme.IO.", "region": "eu-west-1"}).
		AssertRedirectContains("/identities/")

	identity := firstIdentity(client, &workspace)
	if identity.Name != "acme.io" || identity.Kind != models.DomainIdentity || identity.Status != models.IdentityPending {
		t.Errorf("identity = %s %s %s", identity.Name, identity.Kind, identity.Status)
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == identity.ID })
}

func TestCampaignManagersCannotAddDomains(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.CampaignManager)
	as := client.ActingAs(&user)

	as.PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "acme.io", "region": "eu-west-1"}).AssertForbidden()
	as.Get("/w/"+workspace.Slug+"/identities").AssertOK().AssertProp("can_manage", false)
}

func TestIdentitiesNeedARegionThatHasFinishedSettingUp(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	check(model.Update(client.Context(), &region, db.Values{"wiring_status": models.WiringPending}))

	for _, region := range []string{"eu-west-1", "us-east-1"} {
		client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "acme.io", "region": region}).
			AssertUnprocessable().
			AssertInvalid("region")
	}
}

func TestADomainIsAddedOncePerRegion(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "acme.io", "region": "eu-west-1"}).
		AssertUnprocessable().
		AssertInvalid("name")
}

func TestSendersMustBeDomainsOrAddresses(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.Owner)

	for _, name := range []string{"not a domain", "acme", "-acme.io", "hello@acme", "a b@acme.io"} {
		client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": name, "region": "eu-west-1"}).
			AssertUnprocessable().
			AssertInvalid("name")
	}
}

func TestTheDetailPageListsRecordsAndSenders(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace, region := sendingMember(client, models.CampaignManager)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerifying)
	check(model.Create(ctx, &models.DnsRecord{
		IdentityID: domain.ID,
		Purpose:    dns.MailFromMx,
		RecordType: dns.MX,
		Host:       "mail.acme.io",
		Value:      "feedback-smtp.eu-west-1.amazonses.com",
		Priority:   new(int32(10)),
		Status:     models.RecordPending,
	}))
	check(model.Create(ctx, &models.Sender{WorkspaceID: workspace.ID, IdentityID: domain.ID, LocalPart: "hello"}))
	as := client.ActingAs(&user)

	as.Get(identityPath(&workspace, &domain)).
		AssertOK().
		AssertInertia("identities/Index").
		AssertProp("selected.identity.status", "verifying").
		AssertProp("addresses.0.address", "hello@acme.io").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.First("selected.records", func(record *webtest.JSON) {
				record.Equals("record_type", "MX").Equals("priority", 10).Equals("status", "pending").Etc()
			})
			props.First("selected.senders", func(sender *webtest.JSON) { sender.Equals("local_part", "hello").Etc() })
		})

	as.Get("/w/"+workspace.Slug+"/identities").
		AssertInertia("identities/Index").
		AssertProp("regions.0.region", "eu-west-1").
		AssertProp("regions.0.production", true).
		AssertProp("identities.0.name", "acme.io").
		AssertProp("identities.0.senders_count", 1)
}

func TestOtherWorkspacesDomainsAreNotFound(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.Owner)
	other := client.Create(factories.Workspace)
	otherRegion := tests.SendingRegion(client, &other, "eu-west-1")
	theirs := addedDomain(client, &otherRegion, "theirs.io", models.IdentityVerified)
	as := client.ActingAs(&user)

	as.Get(identityPath(&workspace, &theirs)).AssertNotFound()
	as.Delete(identityPath(&workspace, &theirs)).AssertNotFound()
	as.PostJSON(identityPath(&workspace, &theirs)+"/senders", map[string]any{"local_part": "hello"}).AssertNotFound()

	client.AssertModelExists(&theirs)
}

func TestSendersAreAddedOnce(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace, region := sendingMember(client, models.Developer)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerified)
	as := client.ActingAs(&user).WithHeader("Referer", identityPath(&workspace, &domain))
	senders := identityPath(&workspace, &domain) + "/senders"

	as.PostJSON(senders, map[string]any{"local_part": "Support", "reply_to": "help@acme.io"}).AssertRedirect(identityPath(&workspace, &domain))
	as.PostJSON(senders, map[string]any{"local_part": "SUPPORT"}).AssertUnprocessable().AssertInvalid("local_part")

	added := must(model.Related[models.Sender](&domain, "senders").Get(ctx))
	if len(added) != 1 || added[0].LocalPart != "support" || *added[0].ReplyTo != "help@acme.io" {
		t.Fatalf("senders = %+v", added)
	}

	as.Delete(senders + "/" + added[0].ID.String()).AssertRedirect(identityPath(&workspace, &domain))
	client.AssertDatabaseEmpty("senders")
}

func TestCheckingAFailedDomainStartsOver(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	started := workflowtest.New(client)
	user, workspace, region := sendingMember(client, models.Owner)
	domain := addedDomain(client, &region, "acme.io", models.IdentityFailed)
	check(model.Update(ctx, &domain, db.Values{"last_error": "the DNS records weren't found in time", "check_attempts": 40}))

	client.ActingAs(&user).WithHeader("Referer", identityPath(&workspace, &domain)).Post(identityPath(&workspace, &domain)+"/dns-checks", nil).AssertRedirect(identityPath(&workspace, &domain))

	domain = identityNow(client, domain)
	if domain.Status != models.IdentityPending || domain.LastError != nil || domain.CheckAttempts != 0 {
		t.Errorf("identity = %s, %v, %d attempts", domain.Status, domain.LastError, domain.CheckAttempts)
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == domain.ID })
}

func TestDeletingADomainRemovesItFromSES(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Admin)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerified)

	client.ActingAs(&user).Delete(identityPath(&workspace, &domain)).AssertRedirect("/w/" + workspace.Slug + "/identities")

	client.AssertModelMissing(&domain)
	if calls := tests.FakeAWS(client).CallsTo("ses:DeleteEmailIdentity"); calls != 1 {
		t.Errorf("DeleteEmailIdentity calls = %d; want 1", calls)
	}
}

func TestIdentitiesAlreadyInSESAreListedForImport(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Admin)
	target := aws.Target{Connection: region.AwsConnectionID, Region: "eu-west-1"}
	fake := tests.FakeAWS(client)
	for _, name := range []string{"acme.io", "hello@example.com", "example.com"} {
		must(fake.CreateEmailIdentity(client.Context(), target, name, ""))
	}
	addedDomain(client, &region, "example.com", models.IdentityVerified)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/identity-imports").
		AssertProp("regions.0.region", "eu-west-1").
		AssertProp("regions.0.identities.0.name", "acme.io").
		AssertProp("regions.0.identities.1.name", "hello@example.com").
		AssertPropMissing("regions.0.identities.2")
}

func TestCampaignManagersCannotImport(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.CampaignManager)

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/identity-imports").AssertForbidden()
}

func TestADomainAlreadyInSESIsImportedAndLeftThere(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	started := workflowtest.New(client)
	user, workspace, region := sendingMember(client, models.Admin)
	target := aws.Target{Connection: region.AwsConnectionID, Region: "eu-west-1"}
	fake := tests.FakeAWS(client)
	must(fake.CreateEmailIdentity(client.Context(), target, "acme.io", ""))
	as := client.ActingAs(&user).WithoutRedirects()

	as.PostJSON("/w/"+workspace.Slug+"/identities", map[string]string{"name": "acme.io", "region": "eu-west-1"}).
		AssertStatus(http.StatusFound)
	domain := firstIdentity(client, &workspace)
	if !domain.Imported {
		t.Fatal("the domain wasn't imported")
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == domain.ID })

	as.Delete(identityPath(&workspace, &domain)).AssertStatus(http.StatusFound)

	client.AssertModelMissing(&domain)
	if calls := fake.CallsTo("ses:DeleteEmailIdentity"); calls != 0 {
		t.Errorf("DeleteEmailIdentity calls = %d; want 0", calls)
	}
	if found := must(fake.EmailIdentity(client.Context(), target, "acme.io")); found == nil {
		t.Error("the domain was removed from SES")
	}
}

func TestSingleAddressesCanBeVerified(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, _ := sendingMember(client, models.Developer)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "Founder@Gmail.com", "region": "eu-west-1"}).
		AssertRedirectContains("/identities/")

	identity := firstIdentity(client, &workspace)
	if identity.Kind != models.EmailIdentity || identity.Name != "founder@gmail.com" {
		t.Errorf("identity = %s %s", identity.Kind, identity.Name)
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == identity.ID })
}

func TestCheckingRestartsARunThatWasLost(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, region := sendingMember(client, models.Owner)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerifying)

	client.ActingAs(&user).WithHeader("Referer", identityPath(&workspace, &domain)).Post(identityPath(&workspace, &domain)+"/dns-checks", nil).AssertRedirect(identityPath(&workspace, &domain))

	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == domain.ID })
}

func TestInternationalizedDomainsCanBeAdded(t *testing.T) {
	client := tests.New(t)
	workflowtest.New(client)
	user, workspace, _ := sendingMember(client, models.Owner)

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/identities", map[string]any{"name": "example.xn--p1ai", "region": "eu-west-1"}).
		AssertRedirectContains("/identities/")

	if name := firstIdentity(client, &workspace).Name; name != "example.xn--p1ai" {
		t.Errorf("name = %s", name)
	}
}

func TestEmailAddressesHaveNoSenders(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	address := tests.Identity(client, &region, models.EmailIdentity, "founder@acme.io")

	client.ActingAs(&user).PostJSON(identityPath(&workspace, &address)+"/senders", map[string]any{"local_part": "support"}).AssertNotFound()
}

func TestCheckingARunningVerificationWakesItUp(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Owner)
	domain := addedDomain(client, &region, "acme.io", models.IdentityPending)
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID}).AssertWaitingFor(workflows.CheckNow(domain.ID))

	client.ActingAs(&user).WithHeader("Referer", identityPath(&workspace, &domain)).Post(identityPath(&workspace, &domain)+"/dns-checks", nil).AssertRedirect(identityPath(&workspace, &domain))

	if calls := tests.FakeAWS(client).CallsTo("ses:CreateEmailIdentity"); calls != 1 {
		t.Errorf("CreateEmailIdentity calls = %d; want 1", calls)
	}
}

func TestAPendingAddressGetsAFreshVerificationEmail(t *testing.T) {
	client := tests.New(t)
	started := workflowtest.New(client)
	user, workspace, region := sendingMember(client, models.Developer)
	address := tests.Identity(client, &region, models.EmailIdentity, "me@solo.dev")

	client.ActingAs(&user).Post(identityPath(&workspace, &address)+"/resends", nil).AssertRedirect(identityPath(&workspace, &address))

	if calls := tests.FakeAWS(client).CallsTo("ses:DeleteEmailIdentity"); calls != 1 {
		t.Errorf("DeleteEmailIdentity calls = %d; want 1", calls)
	}
	started.AssertStarted(func(w workflows.VerifyIdentity) bool { return w.IdentityID == address.ID })
}

func TestMembersSendATestToThemselves(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	user, workspace, region := sendingMember(client, models.Developer)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerified)

	client.ActingAs(&user).Post(identityPath(&workspace, &domain)+"/test-sends", nil).
		AssertRedirect(identityPath(&workspace, &domain))

	message := firstMessage(client, &workspace)
	if message.Source != models.FromTest || message.FromAddress != "test@acme.io" || message.RecipientsPreview != user.Email {
		t.Errorf("message = %s %s %s", message.Source, message.FromAddress, message.RecipientsPreview)
	}
}

func TestADomainWithInboxesIsNotDeleted(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	inbox := receivingInbox(client, &workspace)
	domain := must(model.Find[models.Identity](client.Context(), inbox.IdentityID))
	tests.FakeAWS(client).ReceiveEmail("eu-west-1", "support@in.acme.io", rawEmail("jane@example.com", "Help", ""))
	check(client.Tick("ses.inbound"))

	client.ActingAs(&user).DeleteJSON(identityPath(&workspace, &domain)).
		AssertInvalid("identity").
		AssertJSONPath("errors.identity.0", "acme.io has 1 inbox and 1 conversation. Delete the inbox first.")

	client.AssertModelExists(&domain)
	client.AssertModelExists(&inbox)
}

func TestADomainSESWouldNotDeleteStays(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Admin)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerified)
	tests.FakeAWS(client).FailNext("ses:DeleteEmailIdentity", 1)

	client.ActingAs(&user).Delete(identityPath(&workspace, &domain)).AssertServerError()

	client.AssertModelExists(&domain)
	client.AssertDatabaseMissing("audit_logs", db.Values{"action": "identity.deleted"})
}

func TestAddressesShowTheirRegionAndTheRegionsLeftToAdd(t *testing.T) {
	client := multiRegion(t)
	ctx := client.Context()
	owner, workspace, region := sendingMember(client, models.Owner)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerified)
	check(model.Create(ctx, &models.Sender{WorkspaceID: workspace.ID, IdentityID: domain.ID, LocalPart: "hello"}))

	client.ActingAs(&owner).Get("/w/"+workspace.Slug+"/identities").
		AssertInertia("identities/Index").
		AssertProp("addresses.0.region", "eu-west-1").
		AssertProp("identities.0.region", "eu-west-1").
		AssertProp("can_manage_aws", true).
		AssertProp("available", []any{"us-east-1"})
}
