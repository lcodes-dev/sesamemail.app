package feature_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/models"
	"app/services"
	"app/tests"
)

func TestSuppressingAnAddressPushesItToEverySESRegion(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	tests.SendingRegion(client, &workspace, "us-east-1")
	ctx := client.Context()
	connection := *must(models.ConnectionOf(ctx, &workspace))
	driver := must(services.From(ctx).AWS())
	path := "/w/" + workspace.Slug + "/suppressions"

	client.ActingAs(&user).PostJSON(path, map[string]any{"email": "Gone@Example.com", "note": "Asked not to be emailed"}).
		AssertRedirect(path)

	for _, region := range []string{"eu-west-1", "us-east-1"} {
		list := must(driver.AccountSuppressions(ctx, connection.Target(region)))
		if len(list) != 1 || list[0].Email != "gone@example.com" || list[0].Reason != "BOUNCE" {
			t.Errorf("%s suppressions = %+v", region, list)
		}
	}
}

func TestRemovingASuppressionLiftsItFromEverySESRegion(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	tests.SendingRegion(client, &workspace, "us-east-1")
	ctx := client.Context()
	connection := *must(models.ConnectionOf(ctx, &workspace))
	driver := must(services.From(ctx).AWS())
	check(models.Suppress(ctx, workspace.ID, "gone@example.com", models.Bounced, "manual", models.Origin{}))
	for _, region := range []string{"eu-west-1", "us-east-1"} {
		check(driver.Suppress(ctx, connection.Target(region), "gone@example.com", "BOUNCE"))
	}
	suppression := must(model.Related[models.Suppression](&workspace, "suppressions").First(ctx))
	path := "/w/" + workspace.Slug + "/suppressions"

	client.ActingAs(&user).Delete(path + "/" + suppression.ID.String()).AssertRedirect(path)

	client.AssertDatabaseEmpty("suppressions")
	for _, region := range []string{"eu-west-1", "us-east-1"} {
		if list := must(driver.AccountSuppressions(ctx, connection.Target(region))); len(list) != 0 {
			t.Errorf("%s suppressions = %+v", region, list)
		}
	}
}

func TestSyncSuppressionsPullsAndPushesAcrossRegions(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	tests.SendingRegion(client, &workspace, "us-east-1")
	ctx := client.Context()
	connection := *must(models.ConnectionOf(ctx, &workspace))
	driver := must(services.From(ctx).AWS())
	check(models.Suppress(ctx, workspace.ID, "local@example.com", models.Bounced, "manual", models.Origin{}))
	check(driver.Suppress(ctx, connection.Target("us-east-1"), "remote@example.com", "COMPLAINT"))
	check(driver.Suppress(ctx, connection.Target("us-east-1"), "remote-bounce@example.com", "BOUNCE"))
	path := "/w/" + workspace.Slug + "/suppressions"

	client.ActingAs(&user).Post(path+"/sync", nil).AssertRedirect(path)

	remote := must(model.Query[models.Suppression]().WhereEq("workspace_id", workspace.ID).WhereEq("email", "remote@example.com").First(ctx))
	if remote.Reason != models.Complained || remote.Source == nil || *remote.Source != "ses:us-east-1" ||
		remote.Detail == nil || *remote.Detail != "Synced from AWS SES (us-east-1)" {
		t.Errorf("remote suppression = %+v", remote)
	}
	bounced := must(model.Query[models.Suppression]().WhereEq("workspace_id", workspace.ID).WhereEq("email", "remote-bounce@example.com").First(ctx))
	if bounced.Reason != models.Bounced || bounced.Source == nil || *bounced.Source != "ses:us-east-1" {
		t.Errorf("bounced suppression = %+v", bounced)
	}
	for _, region := range []string{"eu-west-1", "us-east-1"} {
		list := must(driver.AccountSuppressions(ctx, connection.Target(region)))
		emails := make([]string, len(list))
		for i, address := range list {
			emails[i] = address.Email
		}
		slices.Sort(emails)
		want := []string{"local@example.com", "remote-bounce@example.com", "remote@example.com"}
		if !slices.Equal(emails, want) {
			t.Errorf("%s suppressions = %v, want %v", region, emails, want)
		}
	}
	for _, region := range must(connection.SortedRegions(ctx)) {
		if region.SuppressionsSyncedAt == nil || region.SuppressionSyncError != nil {
			t.Errorf("%s = synced %v, error %v", region.Region, region.SuppressionsSyncedAt, region.SuppressionSyncError)
		}
	}
}

func TestImportingSuppressionsQueuesSync(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	path := "/w/" + workspace.Slug + "/suppressions/imports"
	upload := webtest.File{Field: "file", Name: "bounces.csv", Content: []byte("address\nGone@Example.com\n")}

	client.ActingAs(&user).Upload(path, nil, upload).AssertRedirectContains("/suppressions")

	queued.AssertPushed(func(job queuetest.Job[actions.SyncSuppressions]) bool {
		return job.Job.WorkspaceID == workspace.ID
	})
}

func TestSuppressionsFilterBySearchAndReason(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	ctx := client.Context()
	check(models.Suppress(ctx, workspace.ID, "bounce@example.com", models.Bounced, "ses", models.Origin{}))
	check(models.Suppress(ctx, workspace.ID, "complaint@example.com", models.Complained, "ses", models.Origin{}))
	check(models.Suppress(ctx, workspace.ID, "manual@example.com", models.Manual, "manual", models.Origin{}))
	as := client.ActingAs(&user)
	path := "/w/" + workspace.Slug + "/suppressions"

	as.Get(path).
		AssertProp("counts.total", 3).
		AssertProp("counts.bounce", 1).
		AssertProp("counts.complaint", 1).
		AssertProp("counts.manual", 1).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("suppressions.data", 3).Etc() })
	as.Get(path+"?reason=bounce").
		AssertProp("filters.reason", "bounce").
		AssertProp("suppressions.data.0.email", "bounce@example.com").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("suppressions.data", 1).Etc() })
	as.Get(path+"?q=COMPLAINT").
		AssertProp("filters.q", "complaint").
		AssertProp("suppressions.data.0.email", "complaint@example.com").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("suppressions.data", 1).Etc() })
}

func TestAccessDeniedDuringSuppressionSyncIsRecordedOnTheRegion(t *testing.T) {
	client := tests.New(t)
	tests.FastControlPlane(client)
	user, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")
	tests.SendingRegion(client, &workspace, "us-east-1")
	ctx := client.Context()
	connection := *must(models.ConnectionOf(ctx, &workspace))
	driver := must(services.From(ctx).AWS())
	check(models.Suppress(ctx, workspace.ID, "local@example.com", models.Bounced, "manual", models.Origin{}))
	tests.FakeAWS(client).DenyIn("us-east-1", "ses:ListSuppressedDestinations")
	path := "/w/" + workspace.Slug + "/suppressions"

	client.ActingAs(&user).Post(path+"/sync", nil).AssertRedirect(path)

	regions := must(connection.SortedRegions(ctx))
	ireland, virginia := regions[0], regions[1]
	if ireland.SuppressionSyncError != nil || ireland.SuppressionsSyncedAt == nil {
		t.Errorf("eu-west-1 = synced %v, error %v", ireland.SuppressionsSyncedAt, ireland.SuppressionSyncError)
	}
	if virginia.SuppressionSyncError == nil || !strings.Contains(*virginia.SuppressionSyncError, "ses:ListSuppressedDestinations") ||
		virginia.SuppressionsSyncedAt != nil {
		t.Errorf("us-east-1 = synced %v, error %v", virginia.SuppressionsSyncedAt, virginia.SuppressionSyncError)
	}
	if list := must(driver.AccountSuppressions(ctx, connection.Target("eu-west-1"))); len(list) != 1 || list[0].Email != "local@example.com" {
		t.Errorf("eu-west-1 suppressions = %+v", list)
	}
	response := client.ActingAs(&user).Get(path).AssertOK()
	statuses := response.Prop[[]map[string]any]("sync_regions")
	if len(statuses) != 2 || statuses[1]["region"] != "us-east-1" || statuses[1]["sync_error"] == nil ||
		statuses[1]["permission_error"] != true || statuses[0]["permission_error"] != false {
		t.Errorf("sync_regions = %+v", statuses)
	}
}
