package feature_test

import (
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/audience"
	"app/models"
	"app/tests"
)

func uploaded(client *laraveltest.Client, list *models.ContactList, fixture string, attested bool) models.ContactImport {
	imp := models.ContactImport{WorkspaceID: list.WorkspaceID, ListID: list.ID, Filename: fixture, Attested: attested, Status: models.ImportQueued}
	check(model.Create(client.Context(), &imp))
	check(storage.Put(client.Context(), imp.Path(), must(os.ReadFile("testdata/"+fixture))))

	return imp
}

func contactNamed(client *laraveltest.Client, workspace *models.Workspace, email string) models.Contact {
	return must(model.Query[models.Contact]().WhereEq("workspace_id", workspace.ID).WhereEq("email", email).First(client.Context()))
}

func csvFile() webtest.File {
	return webtest.File{Field: "file", Name: "contacts.csv", Content: must(os.ReadFile("testdata/contacts.csv"))}
}

func TestAnAttestedImportSubscribesEveryoneItCanAndCountsTheRest(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queued := queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	joined(client, &list, "bob@example.com", true)
	gone := joined(client, &list, "gone@example.com", true)
	check(audience.Unsubscribe(client.Context(), &list, &gone, audience.Consent{Kind: models.ConsentUnsubscribed}))
	check(models.Suppress(client.Context(), workspace.ID, "blocked@example.com", models.Bounced, "test", models.Origin{}))
	imp := uploaded(client, &list, "contacts.csv", true)

	client.Attempt(audience.ImportContacts{ImportID: imp.ID}).AssertSucceeded()

	imp = must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if imp.Status != models.ImportDone || imp.FinishedAt == nil {
		t.Errorf("status = %s", imp.Status)
	}
	if got := [6]int{imp.Total, imp.Imported, imp.Updated, imp.Invalid, imp.Duplicates, imp.Suppressed}; got != [6]int{8, 3, 1, 1, 1, 2} {
		t.Errorf("counts = %v", got)
	}
	if must(storage.Exists(client.Context(), imp.Path())) {
		t.Error("the upload wasn't deleted")
	}

	for _, email := range []string{"ana@example.com", "bob@example.com", "carla@example.com", "dave@example.com"} {
		if status := statusOn(client, &list, email); status != models.MemberSubscribed {
			t.Errorf("%s = %s", email, status)
		}
	}
	if status := statusOn(client, &list, "gone@example.com"); status != models.MemberUnsubscribed {
		t.Errorf("gone = %s", status)
	}
	if status := statusOn(client, &list, "blocked@example.com"); status != "" {
		t.Errorf("blocked = %s", status)
	}
	queued.AssertNothingPushed()

	ana := contactNamed(client, &workspace, "ana@example.com")
	if ana.Name == nil || *ana.Name != "Ana Lima" || ana.Attributes.V["company"] != "Acme, Inc." || ana.Attributes.V["plan"] != "pro" || len(ana.Attributes.V) != 2 {
		t.Errorf("ana = %v %v", ana.Name, ana.Attributes.V)
	}
	carla := contactNamed(client, &workspace, "carla@example.com")
	if carla.Name == nil || *carla.Name != `Carla "CJ" Jones` || carla.Attributes.V["company"] != "Multi\nline" {
		t.Errorf("carla = %v %q", carla.Name, carla.Attributes.V)
	}

	attested := must(model.Query[models.ConsentRecord]().WhereEq("kind", models.ConsentImportAttested).Count(client.Context()))
	if attested != 3 {
		t.Errorf("attested = %d", attested)
	}
}

func TestAnImportWithoutConsentAsksEachContactToConfirm(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queued := queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	imp := uploaded(client, &list, "contacts.csv", false)

	client.Attempt(audience.ImportContacts{ImportID: imp.ID}).AssertSucceeded()

	if status := statusOn(client, &list, "ana@example.com"); status != models.MemberPending {
		t.Errorf("ana = %s", status)
	}
	queued.AssertPushedTimes[audience.SendConfirmation](6)
	client.AssertDatabaseCount("consent_records", 0)
}

func TestAFileWithoutAnEmailColumnFailsWithAReason(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	imp := uploaded(client, &list, "no-email.csv", true)

	client.Attempt(audience.ImportContacts{ImportID: imp.ID}).AssertSucceeded()

	imp = must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if imp.Status != models.ImportFailed || imp.Error == nil || *imp.Error != "The file needs an email column." {
		t.Errorf("import = %s %v", imp.Status, imp.Error)
	}
	client.AssertDatabaseCount("contacts", 0)
}

func TestUploadingACSVQueuesTheImportAndTheListShowsIt(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	queued := queuetest.New(client)
	user, workspace := tests.Member(client, models.CampaignManager)
	list := newList(client, &workspace, true)
	as := client.ActingAs(&user)

	as.Upload(listPath(&workspace, &list)+"/contact-imports", url.Values{"attested": {"1"}}, csvFile()).
		AssertRedirectContains(listPath(&workspace, &list))

	imp := must(model.Query[models.ContactImport]().First(client.Context()))
	if imp.Filename != "contacts.csv" || !imp.Attested || imp.CreatedBy == nil || *imp.CreatedBy != user.ID {
		t.Errorf("import = %s %v %v", imp.Filename, imp.Attested, imp.CreatedBy)
	}
	client.Disk("local").AssertExists(imp.Path())
	queued.AssertPushed(func(job queuetest.Job[audience.ImportContacts]) bool { return job.Job.ImportID == imp.ID })

	as.Get(listPath(&workspace, &list)).AssertInertia("contact_lists/Show").AssertProp("import.status", "queued")
}

func TestDevelopersCannotImport(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	user, workspace := tests.Member(client, models.Developer)
	list := newList(client, &workspace, true)

	client.ActingAs(&user).Upload(listPath(&workspace, &list)+"/contact-imports", url.Values{"attested": {"1"}}, csvFile()).
		AssertForbidden()
}

func TestAnImportThatFailsForGoodShowsFailedAndDropsTheFile(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk())
	_, workspace := tests.Member(client, models.Owner)
	list := newList(client, &workspace, true)
	imp := uploaded(client, &list, "contacts.csv", true)
	check(model.Update(client.Context(), &imp, db.Values{"status": models.ImportRunning}))
	job := audience.ImportContacts{ImportID: imp.ID}

	options := job.JobOptions()
	if options.Queue != "imports" || options.Tries != 3 || options.Timeout != 30*time.Minute {
		t.Errorf("options = %+v", options)
	}

	check(job.Failed(client.Context(), errors.New("worker stopped")))

	imp = must(model.Find[models.ContactImport](client.Context(), imp.ID))
	if imp.Status != models.ImportFailed || imp.Error == nil || imp.FinishedAt == nil {
		t.Errorf("import = %s %v", imp.Status, imp.Error)
	}
	if must(storage.Exists(client.Context(), imp.Path())) {
		t.Error("the upload wasn't deleted")
	}
}
