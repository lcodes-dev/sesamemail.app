package feature_test

import (
	"slices"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	"app/jobs"
	"app/models"
	"app/ses/ingest"
	"app/tests"
)

// unreachable makes Sesame know the domain gets no mail.
func unreachable(client *laraveltest.Client, domain string) {
	check(db.Table("email_domains").Insert(client.Context(), db.Values{
		"domain": domain, "provider": models.OtherProvider, "has_mx": false, "checked_at": date.Now(client.Context()), "created_at": date.Now(client.Context()),
	}))
}

func TestACheckedImportLeavesOutAddressesThatCantGetMail(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	unreachable(client, "gone-import.example")
	imp := models.ContactImport{WorkspaceID: list.WorkspaceID, ListID: list.ID, Filename: "a.csv", Attested: true, Checked: true, Status: models.ImportQueued}
	check(model.Create(client.Context(), &imp))
	check(storage.Put(client.Context(), imp.Path(), []byte("email\nana@example.com\nbo@gmial.com\ncy@mailinator.com\ndi@gone-import.example\n")))

	client.Attempt(jobs.ImportContacts{ImportID: imp.ID}).AssertSucceeded()

	imp = must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if imp.Imported != 1 || imp.Flagged != 3 || !slices.Contains(imp.FlaggedExamples.V, "bo@gmial.com") {
		t.Errorf("imported %d and left out %d: %v", imp.Imported, imp.Flagged, imp.FlaggedExamples)
	}
}

func TestTheAPISaysWhenAnAddressLooksWrong(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	user, workspace := tests.Member(client, models.Owner)
	_, key := issued(client, &workspace, &user)

	client.WithToken(key).PutJSON("/v1/contacts/info@gmial.com", map[string]any{}).AssertCreated().
		AssertJSONPath("email_check.problem", "mistyped").
		AssertJSONPath("email_check.suggestion", "info@gmail.com").
		AssertJSONPath("email_check.role", true)
}

func TestACampaignSkipsDomainsWithoutMail(t *testing.T) {
	client := tests.New(t)
	s := setupCampaign(client)
	unreachable(client, "gone-campaign.example")

	campaign := s.sending(client, "a@gone-campaign.example")

	recipient := must(model.Related[models.CampaignRecipient](&campaign, "recipients").WhereEq("email", "a@gone-campaign.example").First(client.Context()))
	if recipient.Status != models.RecipientSkipped {
		t.Errorf("status = %s, want skipped", recipient.Status)
	}
}

func TestAnAddressSESWouldNotSendToIsNoBounce(t *testing.T) {
	client := tests.New(t)
	s, region := ingestible(client)
	event := bounce(*region.ConfigSet)
	event["bounce"].(map[string]any)["bounceSubType"] = "EmailValidationSuppressed"

	check(ingest.Ingest(client.Context(), &region, notification(topic, event)))

	stored := storedEvents(client, &s.workspace)
	if len(stored) != 1 || stored[0].Refusal == nil || *stored[0].Refusal != models.NeverSent {
		t.Errorf("events = %+v", stored)
	}
	client.AssertDatabaseCount("suppressions", 0)
	client.AssertDatabaseMissing("usage_daily", db.Values{"metric": models.UsageBounced})
}
