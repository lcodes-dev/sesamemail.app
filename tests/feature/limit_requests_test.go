package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/models"
	"app/tests"
)

const shopUseCase = "Order receipts and shipping updates for customers of our online shop."

// tenantOf is a tenant member with a quota of 200 a day in eu-west-1.
func tenantOf(client *laraveltest.Client, role models.Role, status models.SendingStatus) (models.User, models.Workspace, models.WorkspaceRegion) {
	user, workspace := tests.TenantMember(client, role)
	check(model.Update(client.Context(), &workspace, db.Values{"sending_status": status}))
	region := tests.TenantRegion(client, &workspace, "eu-west-1")
	check(model.Update(client.Context(), &region, db.Values{"daily_quota": 200}))

	return user, workspace, region
}

func ask(client *laraveltest.Client, user *models.User, workspace *models.Workspace, quota int) *webtest.Response {
	return client.ActingAs(user).PostJSON("/w/"+workspace.Slug+"/limit-requests",
		map[string]any{"region": "eu-west-1", "requested_quota": quota, "use_case": shopUseCase})
}

func requestOf(client *laraveltest.Client, workspace *models.Workspace, quota int32) models.LimitRequest {
	return must(model.Related[models.LimitRequest](workspace, "limit_requests").WhereEq("requested_quota", quota).First(client.Context()))
}

func TestLeavingTheSandboxWaitsForAPerson(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := tenantOf(client, models.Owner, models.Sandbox)

	ask(client, &user, &workspace, 1000).AssertRedirect("/w/" + workspace.Slug + "/sending-limits")

	request := requestOf(client, &workspace, 1000)
	if request.Kind != models.LeaveSandbox || request.Status != models.RequestPending || request.CurrentQuota != 200 {
		t.Errorf("request = %s %s %d", request.Kind, request.Status, request.CurrentQuota)
	}
	if quota := regionNow(client, region).DailyQuota; *quota != 200 {
		t.Errorf("quota = %d", *quota)
	}

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/sending-limits").
		AssertInertia("sending_limits/Show").
		AssertProp("requests.0.status", "pending").
		AssertProp("can_request", true)

	ask(client, &user, &workspace, 2000).AssertInvalid("region")
}

func TestSmallIncreasesAreApprovedAtOnce(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := tenantOf(client, models.Admin, models.Active)

	ask(client, &user, &workspace, 5000).AssertRedirect("/w/" + workspace.Slug + "/sending-limits")

	request := requestOf(client, &workspace, 5000)
	if request.Status != models.RequestApproved || request.DecidedBy != nil {
		t.Errorf("request = %s %v", request.Status, request.DecidedBy)
	}
	if quota := regionNow(client, region).DailyQuota; *quota != 5000 {
		t.Errorf("quota = %d", *quota)
	}

	ask(client, &user, &workspace, 20_000).AssertRedirect("/w/" + workspace.Slug + "/sending-limits")
	if status := requestOf(client, &workspace, 20_000).Status; status != models.RequestPending {
		t.Errorf("status = %s", status)
	}
}

func TestOnlyOwnersAndAdminsOfTenantsAsk(t *testing.T) {
	client := tests.New(t)
	developer, workspace, _ := tenantOf(client, models.Developer, models.Active)
	ask(client, &developer, &workspace, 5000).AssertForbidden()

	owner, byo := tests.Member(client, models.Owner)
	ask(client, &owner, &byo, 5000).AssertNotFound()
	client.ActingAs(&owner).Get("/w/" + byo.Slug + "/sending-limits").AssertNotFound()
}

func TestSupportApprovesARequestAndTheTenantLeavesTheSandbox(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := tenantOf(client, models.Owner, models.Sandbox)
	ask(client, &user, &workspace, 1000)
	request := requestOf(client, &workspace, 1000)
	support := tests.PlatformAdmin(client, models.PlatformSupport)

	client.ActingAs(&support).Get("/admin/limit-requests").
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("pending", 1).Etc() })
	client.ActingAs(&support).
		PostJSON("/admin/limit-requests/"+request.ID.String()+"/decisions", map[string]any{"approve": true, "quota": 800}).
		AssertRedirect("/admin/limit-requests")

	request = requestOf(client, &workspace, 1000)
	if request.Status != models.RequestApproved || *request.DecidedBy != support.ID {
		t.Errorf("request = %s %v", request.Status, request.DecidedBy)
	}
	if quota := regionNow(client, region).DailyQuota; *quota != 800 {
		t.Errorf("quota = %d", *quota)
	}
	if status := workspaceNow(client, workspace).SendingStatus; status != models.Active {
		t.Errorf("status = %s", status)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "limit_request.decided", "actor_type": models.ActorPlatformAdmin, "actor_id": support.ID})
}

func TestApprovalsStayWithinWhatTheAccountSends(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := tenantOf(client, models.Owner, models.Sandbox)
	ask(client, &user, &workspace, 1000)
	request := requestOf(client, &workspace, 1000)
	admin := tests.PlatformAdmin(client, models.PlatformOwner)

	client.ActingAs(&admin).
		PostJSON("/admin/limit-requests/"+request.ID.String()+"/decisions", map[string]any{"approve": true, "quota": 60_000}).
		AssertInvalid("quota")

	if status := requestOf(client, &workspace, 1000).Status; status != models.RequestPending {
		t.Errorf("status = %s", status)
	}
	if quota := regionNow(client, region).DailyQuota; *quota != 200 {
		t.Errorf("quota = %d", *quota)
	}
}

func TestADenialSaysWhy(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := tenantOf(client, models.Owner, models.Sandbox)
	ask(client, &user, &workspace, 1000)
	decisions := "/admin/limit-requests/" + requestOf(client, &workspace, 1000).ID.String() + "/decisions"
	admin := client.ActingAs(new(tests.PlatformAdmin(client, models.PlatformOwner)))

	admin.PostJSON(decisions, map[string]any{"approve": false}).AssertInvalid("note")
	admin.PostJSON(decisions, map[string]any{"approve": false, "note": "Tell us how people opt in."}).AssertRedirect("/admin/limit-requests")

	request := requestOf(client, &workspace, 1000)
	if request.Status != models.RequestDenied || *request.DecisionNote != "Tell us how people opt in." {
		t.Errorf("request = %s %v", request.Status, request.DecisionNote)
	}
	if status := workspaceNow(client, workspace).SendingStatus; status != models.Sandbox {
		t.Errorf("status = %s", status)
	}
}
