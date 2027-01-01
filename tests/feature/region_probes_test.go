package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"uuid"

	"app/actions"
	"app/aws"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func regionProbe(t *testing.T, probes []actions.RegionProbe, region string) actions.RegionProbe {
	t.Helper()
	for _, probe := range probes {
		if probe.Region == region {
			return probe
		}
	}
	t.Fatalf("no probe for %s in %+v", region, probes)

	return actions.RegionProbe{}
}

func TestRegionProbesReportProductionSandboxAndIdentities(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	ctx := client.Context()
	workspace := client.Create(factories.Workspace)
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = workspace.ID })
	fake := tests.FakeAWS(client)

	// Create the identities in the past, then resume the clock so they verify before probing.
	client.Travel(-25 * time.Second)
	for _, name := range []string{"one@acme.io", "two@acme.io", "pending@acme.io"} {
		must(fake.CreateEmailIdentity(ctx, aws.Target{Connection: uuid.NewV7(), Region: "ap-south-1"}, name, ""))
	}
	must(fake.CreateEmailIdentity(ctx, aws.Target{Connection: uuid.NewV7(), Region: "us-east-1"}, "east@acme.io", ""))
	fake.DisableRegion("eu-south-1")
	client.TravelBack()

	probes, err := actions.ProbeAvailableRegions(ctx, &connection, []string{"us-west-2", "eu-west-1", "us-east-1", "ap-south-1", "eu-south-1"}, false)
	check(err)

	got := make([]string, len(probes))
	for i, probe := range probes {
		got[i] = probe.Region
	}
	want := []string{"ap-south-1", "us-east-1", "eu-west-1", "us-west-2", "eu-south-1"}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v; want %v", got, want)
	}

	south := regionProbe(t, probes, "ap-south-1")
	if !south.Available || south.ProductionAccess || !south.SendingEnabled || south.Max24h != 200 || south.MaxRate != 1 {
		t.Errorf("ap-south-1 = %+v; want an available sandbox", south)
	}
	if south.IdentitiesCount != 3 || south.VerifiedCount != 2 || south.Error != nil {
		t.Errorf("ap-south-1 identities = %d (%d verified), error %v; want 3 (2 verified)", south.IdentitiesCount, south.VerifiedCount, south.Error)
	}

	east := regionProbe(t, probes, "us-east-1")
	if !east.Available || east.ProductionAccess || east.IdentitiesCount != 1 || east.VerifiedCount != 1 {
		t.Errorf("us-east-1 = %+v; want an available sandbox with 1 verified identity", east)
	}

	ireland := regionProbe(t, probes, "eu-west-1")
	if !ireland.Available || !ireland.ProductionAccess || !ireland.SendingEnabled || ireland.Max24h != 50_000 || ireland.MaxRate != 14 {
		t.Errorf("eu-west-1 = %+v; want an available production region", ireland)
	}
	if ireland.IdentitiesCount != 0 || ireland.VerifiedCount != 0 || ireland.Error != nil {
		t.Errorf("eu-west-1 identities = %d (%d verified), error %v; want none", ireland.IdentitiesCount, ireland.VerifiedCount, ireland.Error)
	}

	oregon := regionProbe(t, probes, "us-west-2")
	if !oregon.Available || oregon.ProductionAccess || oregon.IdentitiesCount != 0 || oregon.VerifiedCount != 0 {
		t.Errorf("us-west-2 = %+v; want an available sandbox without identities", oregon)
	}

	capetown := regionProbe(t, probes, "eu-south-1")
	if capetown.Available || capetown.ProductionAccess || capetown.Error != nil {
		t.Errorf("eu-south-1 = %+v; want an unavailable opt-in region without an error", capetown)
	}

	remaining, err := actions.ProbeAvailableRegions(ctx, &connection, []string{"us-west-2", "us-east-1", "ap-south-1", "eu-south-1"}, false)
	check(err)
	if slices.ContainsFunc(remaining, func(probe actions.RegionProbe) bool { return probe.Region == "eu-west-1" }) {
		t.Error("eu-west-1 stayed in the cached probes after it was enabled")
	}
}

func TestRegionProbeDegradesGracefullyOnPartialFailures(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	ctx := client.Context()
	workspace := client.Create(factories.Workspace)
	connection := client.Create(factories.AwsConnection, func(c *models.AwsConnection) { c.WorkspaceID = workspace.ID })
	fake := tests.FakeAWS(client)
	fake.Deny("ses:ListEmailIdentities")
	fake.DenyIn("us-east-1", "ses:GetAccount")

	probes, err := actions.ProbeAvailableRegions(ctx, &connection, []string{"eu-west-1", "us-east-1"}, false)
	check(err)
	if len(probes) != 2 || probes[0].Region != "eu-west-1" || probes[1].Region != "us-east-1" {
		t.Fatalf("probes = %+v; want eu-west-1 then us-east-1", probes)
	}

	ireland := probes[0]
	if !ireland.Available || !ireland.ProductionAccess || ireland.IdentitiesCount != 0 || ireland.VerifiedCount != 0 || ireland.Error != nil {
		t.Errorf("eu-west-1 = %+v; want available with zero identity counts", ireland)
	}

	east := probes[1]
	if east.Available || east.Error == nil || !strings.Contains(*east.Error, "access denied") {
		t.Errorf("us-east-1 = %+v; want unavailable with a concise access denied error", east)
	}
}

func TestSettingsLoadsRegionProbesOnPartialReload(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "us-east-1")

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/settings/aws").
		AssertOK().
		AssertPropMissing("region_probes").
		ReloadOnly("region_probes").
		AssertOK().
		AssertInertia("settings/Aws").
		AssertProp("region_probes.0.region", "eu-west-1").
		AssertProp("region_probes.0.available", true).
		AssertProp("region_probes.0.production_access", true).
		AssertProp("region_probes.0.max_24h", 50_000)
}

func TestRegionProbeCacheIsBypassedByProbeRefresh(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "us-east-1")
	fake := tests.FakeAWS(client)
	as := client.ActingAs(&user)
	url := "/w/" + workspace.Slug + "/settings/aws"
	availableCount := len(services.From(client.Context()).Sesame.OfferedRegions()) - 1

	as.Get(url).ReloadOnly("region_probes").
		AssertOK().
		AssertProp("region_probes.0.region", "eu-west-1").
		AssertProp("region_probes.0.production_access", true)

	calls := fake.CallsTo("ses:GetAccount")
	if calls != availableCount {
		t.Fatalf("ses:GetAccount calls = %d; want %d", calls, availableCount)
	}

	fake.DisableRegion("eu-west-1")
	as.Get(url).ReloadOnly("region_probes").
		AssertOK().
		AssertProp("region_probes.0.region", "eu-west-1").
		AssertProp("region_probes.0.available", true)
	if got := fake.CallsTo("ses:GetAccount"); got != calls {
		t.Errorf("ses:GetAccount calls after cached load = %d; want %d", got, calls)
	}

	as.Get(url+"?probe_refresh=1").ReloadOnly("region_probes").
		AssertOK().
		AssertProp(fmt.Sprintf("region_probes.%d.region", availableCount-1), "eu-west-1").
		AssertProp(fmt.Sprintf("region_probes.%d.available", availableCount-1), false)
	if got := fake.CallsTo("ses:GetAccount"); got != calls+availableCount {
		t.Errorf("ses:GetAccount calls after refresh = %d; want %d", got, calls+availableCount)
	}
}

func TestMembersCannotProbeRegions(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Member)
	tests.SendingRegion(client, &workspace, "us-east-1")

	client.ActingAs(&user).Get("/w/" + workspace.Slug + "/settings/aws?probe_refresh=1").AssertForbidden()
	if calls := tests.FakeAWS(client).CallsTo("ses:GetAccount"); calls != 0 {
		t.Errorf("ses:GetAccount calls = %d; want none", calls)
	}
}
