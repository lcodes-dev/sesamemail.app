package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/notificationtest"

	"app/actions"
	"app/aws/fake"
	"app/dns"
	"app/models"
	"app/notifications"
	"app/services"
	"app/tests"
	"app/tracking"
)

func TestLinksMoveToTheCustomersDomainOnceItAnswers(t *testing.T) {
	client := tests.New(t)
	notified := notificationtest.New(client)
	services.From(client.Context()).Sesame.TrackingDomains = true
	s := setupCampaign(client)
	aws := tests.FakeAWS(client)
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	path := deliverabilityPath(&s) + "/regions/" + region.ID.String() + "/tracking-domain"
	owner := client.ActingAs(&s.owner)
	host := "links." + s.sender.Name

	owner.Post(path, url.Values{"host": {"links.example.net"}}).AssertInvalid("host")
	owner.Post(path, url.Values{"host": {host}}).AssertRedirectContains("")
	domain := *must(tracking.Of(client.Context(), &region))
	if domain.Status != models.TrackingProving || domain.CertificateHost == nil {
		t.Fatalf("domain = %+v", domain)
	}

	aws.Publish(dns.CNAME, *domain.CertificateHost, *domain.CertificateValue)
	owner.Put(path, url.Values{}).AssertRedirectContains("")
	client.Refresh(&domain)
	if domain.Status != models.TrackingPointing || domain.DistributionHost == nil || aws.TracksAt(region.Region, *region.MktgConfigSet) != "" {
		t.Fatalf("domain = %+v", domain)
	}

	aws.Publish(dns.CNAME, host, *domain.DistributionHost)
	client.Attempt(tracking.Check{DomainID: domain.ID}).AssertSucceeded()
	client.Refresh(&domain)
	if domain.Status != models.TrackingOn || aws.TracksAt(region.Region, *region.MktgConfigSet) != host || aws.TracksAt(region.Region, *region.ConfigSet) != host {
		t.Fatalf("domain = %+v", domain)
	}

	// A record that disappeared must not leave new emails with dead links.
	aws.Publish(dns.CNAME, host, "elsewhere.example.net")
	check(tracking.Watch(client.Context()))
	client.Refresh(&domain)
	if domain.Status != models.TrackingPointing || aws.TracksAt(region.Region, *region.MktgConfigSet) != "" {
		t.Errorf("domain = %+v", domain)
	}
	notified.AssertSentTo[notifications.Notice](&s.owner)

	owner.Delete(path).AssertRedirectContains("")
	owner.Post(path, url.Values{"host": {host}}).AssertRedirectContains("")
	if calls := aws.CallsTo("cloudfront:CreateDistribution"); calls != 1 {
		t.Errorf("distributions = %d, want the first one used again", calls)
	}
}

func TestTrackingDomainsAreOffUnlessTheInstallationWantsThem(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	path := deliverabilityPath(&s) + "/regions/" + s.sender.ConnectionRegionID.String() + "/tracking-domain"

	client.ActingAs(&s.owner).Post(path, url.Values{"host": {"links." + s.sender.Name}}).AssertNotFound()
}

func TestOwnersHearOnceThatTheirIPIsOnABlockList(t *testing.T) {
	client := tests.New(t)
	notified := notificationtest.New(client)
	s := setupCampaign(client)
	aws := tests.FakeAWS(client)
	region := must(model.Find[models.ConnectionRegion](client.Context(), s.sender.ConnectionRegionID))
	client.ActingAs(&s.owner).Post(deliverabilityPath(&s)+"/regions/"+region.ID.String()+"/dedicated-ips", url.Values{}).AssertRedirectContains("")
	aws.Publish(dns.A, "10.2.0.192.bl.spamcop.net", "127.0.0.2")
	aws.Publish(dns.A, "10.2.0.192.psbl.surriel.com", "127.255.255.254")

	check(actions.RefreshDedicatedIPs(client.Context()))
	check(actions.RefreshDedicatedIPs(client.Context()))

	client.Refresh(&region)
	if region.Listings == nil || len(region.Listings.V) != 1 || region.Listings.V[0].Name != fake.DedicatedIP || region.Listings.V[0].List != "SpamCop" {
		t.Errorf("listings = %+v", region.Listings)
	}
	notified.AssertSentTimes[notifications.Notice](1)
}
