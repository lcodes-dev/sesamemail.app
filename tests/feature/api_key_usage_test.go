package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
	"app/tests"
)

func TestMembersCreateApiKeysWithExpiry(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Member)
	as := client.ActingAs(&user)
	base := "/w/" + workspace.Slug
	now := date.Now(client.Context())
	expiresAt := now.Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)

	as.PostJSON(base+"/api-keys", map[string]any{
		"name": "Billing service", "expires_at": expiresAt.Format(time.RFC3339),
	}).AssertRedirect(base + "/developers")

	key := must(model.Related[models.ApiKey](&workspace, "api_keys").First(client.Context()))
	if key.ExpiresAt == nil || !key.ExpiresAt.Equal(expiresAt) {
		t.Errorf("expires_at = %v, want %v", key.ExpiresAt, expiresAt)
	}
	audit := must(model.Query[models.AuditLog]().WhereEq("action", "api_key.created").First(client.Context()))
	if audit.Summary.V["expires_at"] == nil {
		t.Errorf("audit summary = %v, want expires_at", audit.Summary.V)
	}

	as.PostJSON(base+"/api-keys", map[string]any{
		"name": "Old key", "expires_at": now.Add(-time.Hour).Format(time.RFC3339),
	}).AssertUnprocessable().AssertInvalid("expires_at")
	client.AssertDatabaseCount("api_keys", 1)
}

func TestExpiredApiKeysAreRejected(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	expiresAt := date.Now(client.Context()).Add(time.Hour)
	_, plaintext, err := models.IssueApiKey(client.Context(), &workspace, "Short lived", []models.Scope{models.ScopeAll}, &expiresAt, &user)
	check(err)

	client.WithToken(plaintext).GetJSON("/v1/stats").AssertOK()
	client.Travel(2 * time.Hour)

	if _, err := models.ActiveApiKey(client.Context(), plaintext); err == nil {
		t.Error("an expired key was found")
	}
	client.WithToken(plaintext).GetJSON("/v1/stats").AssertUnauthorized()
	asMailgun(client, plaintext).Get("/v3/acme.io/events").AssertUnauthorized()
}

func TestApiKeyUsageAndFailuresAreRecorded(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	key, plaintext := issued(client, &workspace, &user)
	sendOnly, sendOnlyPlaintext, err := models.IssueApiKey(client.Context(), &workspace, "Send only", []models.Scope{models.ScopeSend}, nil, &user)
	check(err)
	as := client.WithToken(plaintext)

	as.GetJSON("/v1/stats").AssertOK()
	as.PostJSON("/v1/send", map[string]any{}).AssertUnprocessable()
	asMailgun(client, plaintext).Get("/v3/acme.io/events").AssertOK()
	client.WithToken(sendOnlyPlaintext).GetJSON("/v1/stats").AssertForbidden().AssertJSONPath("error.code", "scope")

	usage := must(models.ApiKeyUsageSummary(client.Context(), workspace.ID))
	if usage[key.ID].Requests30d != 3 || usage[key.ID].Errors30d != 1 {
		t.Errorf("usage = %+v, want 3 requests and 1 error", usage[key.ID])
	}
	if usage[sendOnly.ID].Requests30d != 1 || usage[sendOnly.ID].Errors30d != 1 {
		t.Errorf("send-only usage = %+v, want 1 request and 1 error", usage[sendOnly.ID])
	}
	client.AssertDatabaseHas("api_key_usage_daily", db.Values{"api_key_id": key.ID, "requests": 3, "errors": 1}).
		AssertDatabaseHas("api_key_usage_daily", db.Values{"api_key_id": sendOnly.ID, "requests": 1, "errors": 1})

	failures := must(models.RecentApiKeyFailures(client.Context(), workspace.ID, 100))
	if len(failures) != 2 {
		t.Fatalf("failures = %+v", failures)
	}
	found := map[int]models.ApiKeyFailureRow{}
	for _, failure := range failures {
		found[failure.Status] = failure
	}
	validation := found[422]
	if validation.ApiKeyID != key.ID || validation.KeyName != "App" || validation.Method != "POST" ||
		validation.Path != "/v1/send" || validation.ErrorCode == nil || *validation.ErrorCode != "validation" ||
		validation.ErrorMessage == nil {
		t.Errorf("validation failure = %+v", validation)
	}
	scope := found[403]
	if scope.ApiKeyID != sendOnly.ID || scope.KeyName != "Send only" || scope.Method != "GET" ||
		scope.Path != "/v1/stats" || scope.ErrorCode == nil || *scope.ErrorCode != "scope" ||
		scope.ErrorMessage == nil {
		t.Errorf("scope failure = %+v", scope)
	}
}

func TestPruningKeepsNinetyDaysOfUsageAndHundredFailuresPerKey(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user, workspace := tests.Member(client, models.Owner)
	first, _ := issued(client, &workspace, &user)
	second, _ := issued(client, &workspace, &user)
	today := date.Of(date.Now(ctx).UTC())

	check(db.Table("api_key_usage_daily").Insert(ctx,
		db.Values{"api_key_id": first.ID, "day": today.AddDays(-91), "requests": 5, "errors": 1},
		db.Values{"api_key_id": first.ID, "day": today.AddDays(-89), "requests": 7, "errors": 0},
	))

	now := date.Now(ctx).UTC()
	rows := []db.Values{}
	for i := range 105 {
		rows = append(rows, db.Values{
			"id": uuid.NewV7(), "workspace_id": workspace.ID, "api_key_id": first.ID,
			"method": "GET", "path": fmt.Sprintf("/v1/stats?n=%d", i), "status": 400,
			"duration_ms": 1, "created_at": now.Add(time.Duration(i) * time.Second),
		})
	}
	for i := range 3 {
		rows = append(rows, db.Values{
			"id": uuid.NewV7(), "workspace_id": workspace.ID, "api_key_id": second.ID,
			"method": "GET", "path": fmt.Sprintf("/v1/stats?n=%d", i), "status": 400,
			"duration_ms": 1, "created_at": now.Add(time.Duration(i) * time.Second),
		})
	}
	check(db.Table("api_key_failures").Insert(ctx, rows...))

	check(models.PruneApiKeyUsage(ctx))

	client.AssertDatabaseCount("api_key_usage_daily", 1).
		AssertDatabaseHas("api_key_usage_daily", db.Values{"api_key_id": first.ID, "day": today.AddDays(-89)}).
		AssertDatabaseMissing("api_key_usage_daily", db.Values{"api_key_id": first.ID, "day": today.AddDays(-91)}).
		AssertDatabaseCount("api_key_failures", 103).
		AssertDatabaseMissing("api_key_failures", db.Values{"api_key_id": first.ID, "path": "/v1/stats?n=0"}).
		AssertDatabaseHas("api_key_failures", db.Values{"api_key_id": first.ID, "path": "/v1/stats?n=5"}).
		AssertDatabaseHas("api_key_failures", db.Values{"api_key_id": first.ID, "path": "/v1/stats?n=104"}).
		AssertDatabaseHas("api_key_failures", db.Values{"api_key_id": second.ID, "path": "/v1/stats?n=0"})
}

func TestDevelopersPageShowsApiKeyUsageExpiryAndFailures(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	expiresAt := date.Now(client.Context()).Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	_, plaintext, err := models.IssueApiKey(client.Context(), &workspace, "Production app", []models.Scope{models.ScopeAll}, &expiresAt, &user)
	check(err)

	client.WithToken(plaintext).GetJSON("/v1/stats").AssertOK()
	client.WithToken(plaintext).PostJSON("/v1/send", map[string]any{}).AssertUnprocessable()

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("keys.0.name", "Production app").
		AssertProp("keys.0.expires_at", expiresAt).
		AssertProp("keys.0.requests_30d", 2).
		AssertProp("keys.0.errors_30d", 1).
		AssertProp("api_failures.0.method", "POST").
		AssertProp("api_failures.0.path", "/v1/send").
		AssertProp("api_failures.0.status", 422).
		AssertProp("api_failures.0.error_code", "validation").
		AssertProp("api_failures.0.key_name", "Production app")
}

func TestExpiredKeysStayOnTheDevelopersPage(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	expiresAt := date.Now(client.Context()).Add(-time.Hour).UTC().Truncate(time.Second)
	_, _, err := models.IssueApiKey(client.Context(), &workspace, "Expired app", []models.Scope{models.ScopeAll}, &expiresAt, &user)
	check(err)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("keys.0.name", "Expired app").
		AssertProp("keys.0.expires_at", expiresAt)
}
