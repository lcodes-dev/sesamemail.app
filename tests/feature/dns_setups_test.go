package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflowtest"

	"app/models"
	"app/tests"
	"app/workflows"
)

func TestTheRunFindsADomainsDNSProvider(t *testing.T) {
	client := tests.New(t)
	domain := pendingIdentity(client, models.DomainIdentity, "cloudflare-acme.io")

	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID}).AssertWaitingFor(workflows.CheckNow(domain.ID))

	if provider := identityNow(client, domain).DnsProvider; provider == nil || *provider != "Cloudflare" {
		t.Errorf("dns provider = %v; want Cloudflare", provider)
	}
}

func TestAnUnsupportedOrForbiddenProviderLeavesTheRecordsToTheOwner(t *testing.T) {
	client := tests.New(t)
	unsupported := pendingIdentity(client, models.DomainIdentity, "acme.io")
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: unsupported.ID}).AssertWaitingFor(workflows.CheckNow(unsupported.ID))

	denied := pendingIdentity(client, models.DomainIdentity, "godaddy-acme.io")
	tests.FakeAWS(client).Deny("ses:CreateDnsSetupUrl")
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: denied.ID}).AssertWaitingFor(workflows.CheckNow(denied.ID))

	for _, domain := range []models.Identity{unsupported, denied} {
		if found := identityNow(client, domain); found.DnsProvider != nil || found.Status != models.IdentityVerifying {
			t.Errorf("%s: provider %v, status %s", found.Name, found.DnsProvider, found.Status)
		}
	}
}

func TestConnectingTheProviderHandsOverASetupLinkAndChecksAtOnce(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Member)
	domain := addedDomain(client, &region, "cloudflare-acme.io", models.IdentityPending)
	run := workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID})
	run.AssertWaitingFor(workflows.CheckNow(domain.ID))

	link := client.ActingAs(&user).WithHeader("Referer", identityPath(&workspace, &domain)).
		Post(identityPath(&workspace, &domain)+"/dns-setups", nil).
		AssertRedirect(identityPath(&workspace, &domain)).
		Flash[string]("dns_setup_url")

	if !strings.Contains(link, "cloudflare") || !strings.Contains(link, "cloudflare-acme.io") {
		t.Errorf("dns_setup_url = %q", link)
	}
	if identityNow(client, domain).DnsSetupStartedAt == nil {
		t.Error("dns setup wasn't marked as started")
	}
	if checks := tests.FakeAWS(client).CallsTo("ses:CreateDnsSetupUrl"); checks != 2 {
		t.Errorf("CreateDnsSetupUrl calls = %d; want 2", checks)
	}
}

func TestADomainWithoutAProviderCantBeConnected(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Member)
	domain := addedDomain(client, &region, "acme.io", models.IdentityVerifying)

	client.ActingAs(&user).Post(identityPath(&workspace, &domain)+"/dns-setups", nil).AssertInvalid("dns_setup")

	if calls := tests.FakeAWS(client).CallsTo("ses:CreateDnsSetupUrl"); calls != 0 {
		t.Errorf("CreateDnsSetupUrl calls = %d; want 0", calls)
	}
}

func TestAProviderThatStoppedSupportingSetupFallsBackToManualRecords(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Member)
	domain := addedDomain(client, &region, "acme.io", models.IdentityPending)
	workflowtest.Start(client, workflows.VerifyIdentity{IdentityID: domain.ID}).AssertWaitingFor(workflows.CheckNow(domain.ID))
	check(model.Update(client.Context(), &domain, db.Values{"dns_provider": "Cloudflare"}))

	client.ActingAs(&user).Post(identityPath(&workspace, &domain)+"/dns-setups", nil).AssertInvalid("dns_setup")

	if found := identityNow(client, domain); found.DnsProvider != nil || found.DnsSetupStartedAt != nil {
		t.Errorf("provider %v, started %v", found.DnsProvider, found.DnsSetupStartedAt)
	}
}

func TestARoleWithoutThePermissionIsAskedToUpdate(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace, region := sendingMember(client, models.Member)
	domain := addedDomain(client, &region, "cloudflare-acme.io", models.IdentityVerifying)
	check(model.Update(client.Context(), &domain, db.Values{"dns_provider": "Cloudflare"}))
	tests.FakeAWS(client).Deny("ses:CreateDnsSetupUrl")

	client.ActingAs(&user).Post(identityPath(&workspace, &domain)+"/dns-setups", nil).AssertInvalid("dns_setup")

	if found := identityNow(client, domain); found.DnsProvider == nil || found.DnsSetupStartedAt != nil {
		t.Errorf("provider %v, started %v", found.DnsProvider, found.DnsSetupStartedAt)
	}
}
