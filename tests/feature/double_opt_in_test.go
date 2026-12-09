package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/internal/audience"
	"app/models"
	"app/tests"
)

func optInList(client *laraveltest.Client, workspace *models.Workspace, name string) models.ContactList {
	list := models.ContactList{WorkspaceID: workspace.ID, Name: name, DoubleOptIn: true, FromAddress: new("news@acme.io")}
	check(model.Create(client.Context(), &list))

	return list
}

func joined(client *laraveltest.Client, list *models.ContactList, email string, attested bool) models.Contact {
	contact, _, err := audience.Subscribe(client.Context(), list, audience.NewMember{Email: email}, audience.Consent{Kind: models.ConsentAPI, Attested: attested})
	check(err)

	return contact
}

func statusOf(client *laraveltest.Client, list *models.ContactList, contact *models.Contact) models.MemberStatus {
	return must(audience.MemberStatusOf(client.Context(), list, contact.ID))
}

func TestPendingMembersGetAConfirmationEmailFromTheListSender(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	tests.VerifiedDomain(client, &workspace, "acme.io")
	list := optInList(client, &workspace, "Product news")

	contact := joined(client, &list, "ana@example.com", false)
	queued.AssertPushed(func(job queuetest.Job[audience.SendConfirmation]) bool {
		return job.Job.ContactID == contact.ID && job.Job.ListID == list.ID
	})

	client.Attempt(audience.SendConfirmation{ListID: list.ID, ContactID: contact.ID}).AssertSucceeded()

	message := must(model.Query[models.Message]().First(client.Context()))
	if message.Source != models.FromSystem || message.FromAddress != "news@acme.io" || message.RecipientsPreview != "ana@example.com" {
		t.Errorf("message = %s %s %s", message.Source, message.FromAddress, message.RecipientsPreview)
	}
	member := must(model.Related[models.ListedContact](&list, "contacts").Find(client.Context(), contact.ID))
	if member.Join.ConfirmSentAt == nil {
		t.Error("confirm_sent_at isn't set")
	}
}

func TestAConfirmationThePipelineRefusesIsDropped(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := optInList(client, &workspace, "News")
	contact := joined(client, &list, "ana@example.com", false)

	client.Attempt(audience.SendConfirmation{ListID: list.ID, ContactID: contact.ID}).AssertSucceeded()

	client.AssertDatabaseCount("messages", 0)
}

func TestTheSignedLinkConfirmsWithAClickNotAVisit(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := optInList(client, &workspace, "News")
	contact := joined(client, &list, "ana@example.com", false)
	link := must(audience.ConfirmationURL(client.Context(), &contact, &list))

	client.Get(link).AssertInertia("public/Confirmation").AssertProp("status", "pending")
	if status := statusOf(client, &list, &contact); status != models.MemberPending {
		t.Errorf("status = %s", status)
	}

	client.WithHeader("User-Agent", "Mail/1.0").Post(link, nil).AssertRedirectContains("/c/")
	if status := statusOf(client, &list, &contact); status != models.MemberSubscribed {
		t.Errorf("status = %s", status)
	}
	consent := must(model.Query[models.ConsentRecord]().First(client.Context()))
	if consent.Kind != models.ConsentConfirmed || consent.UserAgent == nil || *consent.UserAgent != "Mail/1.0" {
		t.Errorf("consent = %s %v", consent.Kind, consent.UserAgent)
	}

	client.Post("/c/"+contact.ID.String()+"/"+list.ID.String(), nil).AssertForbidden()
}

func TestConfirmationLinksExpireAfterAWeek(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := optInList(client, &workspace, "News")
	contact := joined(client, &list, "ana@example.com", false)
	link := must(audience.ConfirmationURL(client.Context(), &contact, &list))

	client.Travel(8 * 24 * time.Hour)

	client.Post(link, nil).AssertForbidden()
}

func TestOneClickUnsubscribesWithoutASession(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	list := optInList(client, &workspace, "News")
	contact := joined(client, &list, "ana@example.com", true)
	link := must(audience.UnsubscribeURL(client.Context(), &contact, &list))

	client.Get(link).AssertInertia("public/Unsubscribe").AssertProp("status", "subscribed")

	client.Post(link, url.Values{"List-Unsubscribe": {"One-Click"}}).AssertOK()
	client.Post(link, nil).AssertOK()
	if status := statusOf(client, &list, &contact); status != models.MemberUnsubscribed {
		t.Errorf("status = %s", status)
	}
	kinds := must(model.Query[models.ConsentRecord]().OrderBy("id").Pluck[models.ConsentKind](client.Context(), "kind"))
	if len(kinds) != 2 || kinds[0] != models.ConsentAPI || kinds[1] != models.ConsentUnsubscribed {
		t.Errorf("kinds = %v", kinds)
	}

	client.Post("/u/"+contact.ID.String()+"/"+list.ID.String(), nil).AssertForbidden()
}

func TestALinkNeverMixesWorkspaces(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	_, other := tests.Member(client, models.Owner)
	ours := optInList(client, &workspace, "News")
	theirs := optInList(client, &other, "Theirs")
	contact := joined(client, &ours, "ana@example.com", true)

	client.Post(must(audience.UnsubscribeURL(client.Context(), &contact, &theirs)), nil).AssertNotFound()
}

func TestThePreferencePageMovesAContactBetweenLists(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	news := optInList(client, &workspace, "News")
	offers := optInList(client, &workspace, "Offers")
	contact := joined(client, &news, "ana@example.com", true)
	joined(client, &offers, "ana@example.com", true)
	check(audience.Unsubscribe(client.Context(), &offers, &contact, audience.Consent{Kind: models.ConsentUnsubscribed}))
	link := must(audience.PreferencesURL(client.Context(), &contact))

	client.Get(link).AssertInertia("public/Preferences").AssertProp("lists.1.name", "Offers")

	client.PutJSON(link, map[string]any{"lists": map[string]bool{news.ID.String(): false, offers.ID.String(): true}}).AssertRedirectContains("/p/")
	if status := statusOf(client, &news, &contact); status != models.MemberUnsubscribed {
		t.Errorf("news = %s", status)
	}
	if status := statusOf(client, &offers, &contact); status != models.MemberSubscribed {
		t.Errorf("offers = %s", status)
	}
}
