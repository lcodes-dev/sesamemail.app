package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"uuid"

	"app/models"
	"app/services/billing"
	"app/tests"
)

type sendingSetup struct {
	workspace models.Workspace
	region    models.WorkspaceRegion
	key       string
}

// sending is an owner's workspace that sends from a verified acme.io in eu-west-1, with a key of scope.
func sending(client *laraveltest.Client, scope models.Scope) sendingSetup {
	user, workspace, region := sendingMember(client, models.Owner)
	addedDomain(client, &region, "acme.io", models.IdentityVerified)
	_, key := issued(client, &workspace, &user, scope)

	return sendingSetup{workspace, region, key}
}

func issued(client *laraveltest.Client, workspace *models.Workspace, user *models.User, scope models.Scope) (models.ApiKey, string) {
	key, plaintext, err := models.IssueApiKey(client.Context(), workspace, "App", scope, user)
	check(err)

	return key, plaintext
}

func email(to string) map[string]any {
	return map[string]any{"from": "Acme <hello@acme.io>", "to": []string{to}, "subject": "Hi", "text": "Hello"}
}

func firstMessage(client *laraveltest.Client, workspace *models.Workspace) models.Message {
	return must(model.Related[models.Message](workspace, "messages").First(client.Context()))
}

func TestASendIsQueuedWithItsContent(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	s := sending(client, models.SendScope)

	client.WithToken(s.key).PostJSON("/v1/send", email("Giulia@Example.com")).
		AssertAccepted().
		AssertJSONPath("state", "queued").
		AssertHeaderPresent("Location")

	message := firstMessage(client, &s.workspace)
	if message.State != models.Queued || message.FromAddress != "hello@acme.io" || message.RecipientsPreview != "giulia@example.com" {
		t.Errorf("message = %s %s %s", message.State, message.FromAddress, message.RecipientsPreview)
	}
	payload := must(model.Find[models.TransientPayload](client.Context(), message.ID))
	if to := payload.Content.Value.To; len(to) != 1 || to[0] != "giulia@example.com" {
		t.Errorf("payload to = %v", to)
	}
	client.AssertDatabaseHas("usage_daily", db.Values{"metric": "accepted", "count": 1})
}

func TestRequestsWithoutAValidKeyAreUnauthenticated(t *testing.T) {
	client := tests.New(t)
	sending(client, models.SendScope)

	client.PostJSON("/v1/send", email("a@example.com")).AssertUnauthorized()
	client.WithToken("ssm_live_nope_nope").PostJSON("/v1/send", email("a@example.com")).AssertUnauthorized()
}

func TestReadOnlyKeysCannotSend(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.ReadScope)

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertForbidden().
		AssertJSONPath("error.code", "scope")
}

func TestInvalidRequestsAreRefusedInTheAPIErrorShape(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	as := client.WithToken(s.key)

	as.PostJSON("/v1/send", email("not an address")).
		AssertUnprocessable().
		AssertJSONPath("error.code", "validation").
		AssertJSONPathWhere("error.details", func(details map[string]any) bool { return details["to.0"] != nil })
	as.PostJSON("/v1/send", map[string]any{"from": "hello@acme.io", "to": []string{"a@example.com"}, "subject": "Hi"}).
		AssertUnprocessable().
		AssertJSONPath("error.code", "validation")

	client.AssertDatabaseEmpty("messages")
}

func TestSendersMustBeVerifiedDomainsOrExactAddresses(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	address := tests.Identity(client, &s.region, models.EmailIdentity, "me@solo.dev")
	check(model.Update(client.Context(), &address, db.Values{"status": models.IdentityVerified}))
	as := client.WithToken(s.key)
	from := func(from string) map[string]any {
		return map[string]any{"from": from, "to": []string{"a@example.com"}, "subject": "Hi", "text": "Hello"}
	}

	for _, allowed := range []string{"anyone@acme.io", "me@solo.dev"} {
		as.PostJSON("/v1/send", from(allowed)).AssertAccepted()
	}
	for _, refused := range []string{"someone@solo.dev", "hello@other.io"} {
		as.PostJSON("/v1/send", from(refused)).AssertUnprocessable().AssertJSONPath("error.code", "sender")
	}
}

func TestSandboxRegionsOnlySendToVerifiedOrSimulatorAddresses(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	must(db.Table("connection_regions").WhereEq("id", s.region.ConnectionRegionID).Update(client.Context(), db.Values{"status": models.RegionSandbox}))
	as := client.WithToken(s.key)

	as.PostJSON("/v1/send", email("success@simulator.amazonses.com")).AssertAccepted()
	as.PostJSON("/v1/send", email("team@acme.io")).AssertAccepted()
	as.PostJSON("/v1/send", email("a@example.com")).
		AssertUnprocessable().
		AssertJSONPath("error.code", "sandbox").
		AssertJSONPath("error.details.recipients.0", "a@example.com")
}

func TestRegionsAWSHasStoppedCannotSend(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	must(db.Table("connection_regions").WhereEq("id", s.region.ConnectionRegionID).Update(client.Context(), db.Values{"sending_enabled": false}))

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertConflict().
		AssertJSONPath("error.code", "region")
}

func TestSuppressedRecipientsAreRefused(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	check(models.Suppress(client.Context(), s.workspace.ID, "gone@example.com", models.Bounced, "test", nil))

	client.WithToken(s.key).PostJSON("/v1/send", email("gone@example.com")).
		AssertUnprocessable().
		AssertJSONPath("error.code", "suppression").
		AssertJSONPath("error.details.suppressed.0", "gone@example.com")
}

func TestTheWorkspaceDailyQuotaCountsRecipients(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	check(model.Update(client.Context(), &s.region, db.Values{"daily_quota": 2}))
	as := client.WithToken(s.key)

	as.PostJSON("/v1/send", map[string]any{"from": "hello@acme.io", "to": []string{"a@example.com", "b@example.com"}, "subject": "Hi", "text": "Hello"}).
		AssertAccepted()
	as.PostJSON("/v1/send", email("c@example.com")).
		AssertTooManyRequests().
		AssertJSONPath("error.code", "quota")
}

func TestSuspendedWorkspacesCannotSend(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	check(model.Update(client.Context(), &s.workspace, db.Values{"sending_status": models.Suspended}))

	client.WithToken(s.key).PostJSON("/v1/send", email("a@example.com")).
		AssertForbidden().
		AssertJSONPath("error.code", "workspace_suspended")
}

func TestAnIdempotencyKeyReplaysTheSameRequestOnce(t *testing.T) {
	client := tests.New(t)
	s := sending(client, models.SendScope)
	as := client.WithToken(s.key).WithHeader("Idempotency-Key", "order-42")

	id := as.PostJSON("/v1/send", email("a@example.com")).AssertAccepted().JSON[map[string]any]()["id"]

	as.PostJSON("/v1/send", email("a@example.com")).AssertOK().AssertJSONPath("id", id)
	as.PostJSON("/v1/send", email("b@example.com")).
		AssertConflict().
		AssertJSONPath("error.code", "idempotency_conflict")

	client.AssertDatabaseCount("messages", 1)
}

func TestSendsArePermittedWithoutSaasBilling(t *testing.T) {
	denial, err := billing.Free{}.Admit(context.Background(), uuid.New(), uuid.New(), 10)
	if denial != nil || err != nil {
		t.Errorf("denial = %v, err = %v", denial, err)
	}
}
