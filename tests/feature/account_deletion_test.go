package feature_test

import (
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

// doomedAccount is a user who alone owns a workspace full of data, with a second member, and is a member of
// another owner's workspace.
type doomedAccount struct {
	user, member, otherOwner models.User
	owned, shared            models.Workspace
	assetPath, importPath    string
}

func newDoomedAccount(t *testing.T, client *laraveltest.Client) doomedAccount {
	t.Helper()
	ctx := client.Context()

	user, owned := tests.Member(client, models.Owner)
	member := tests.MemberOf(client, &owned, models.Member)
	otherOwner, shared := tests.Member(client, models.Owner)
	client.Create(factories.Membership.For(&shared, "workspace").For(&user, "user").State(factories.WithRole(models.Member)))

	region := tests.SendingRegion(client, &owned, "eu-west-1")
	tests.Identity(client, &region, models.DomainIdentity, "doomed.example")
	check(db.Table("provision_steps").Insert(ctx, db.Values{
		"id": "00000000-0000-0000-0000-0000000000a1", "subject_type": "connection", "subject_id": region.AwsConnectionID,
		"label": "Connect", "status": "ok", "created_at": date.Now(ctx),
	}))

	list := models.ContactList{WorkspaceID: owned.ID, Name: "Customers"}
	check(model.Create(ctx, &list))
	check(model.Create(ctx, &models.Contact{WorkspaceID: owned.ID, Email: "reader@example.com"}))
	imp := models.ContactImport{WorkspaceID: owned.ID, ListID: list.ID, Filename: "customers.csv", Status: models.ImportDone}
	check(model.Create(ctx, &imp))
	asset := models.TemplateAsset{WorkspaceID: owned.ID, Path: "template-assets/logo.png", Filename: "logo.png", ContentType: "image/png", SHA256: "abc"}
	check(model.Create(ctx, &asset))
	check(storage.Use(models.TemplateAssetDisk).Put(ctx, asset.Path, []byte("png")))
	check(storage.Put(ctx, imp.Path(), []byte("email\nreader@example.com\n")))

	check(db.Table("audit_logs").Insert(ctx,
		db.Values{"id": "00000000-0000-0000-0000-0000000000b1", "workspace_id": nil, "actor_type": "user", "actor_id": user.ID, "action": "user.signed_up", "summary": "{}", "created_at": date.Now(ctx)},
		db.Values{"id": "00000000-0000-0000-0000-0000000000b2", "workspace_id": owned.ID, "actor_type": "user", "actor_id": user.ID, "action": "identity.created", "summary": "{}", "created_at": date.Now(ctx)},
		db.Values{"id": "00000000-0000-0000-0000-0000000000b3", "workspace_id": shared.ID, "actor_type": "user", "actor_id": user.ID, "action": "template.created", "summary": "{}", "created_at": date.Now(ctx)},
	))
	check(db.Table("sessions").Insert(ctx, db.Values{"id": "doomed-session", "user_id": user.ID, "payload": "", "last_activity": date.Now(ctx)}))

	return doomedAccount{user: user, member: member, otherOwner: otherOwner, owned: owned, shared: shared, assetPath: asset.Path, importPath: imp.Path()}
}

func TestDeletingAnAccountErasesWhatOnlyItOwns(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(), laraveltest.FakeDisk(models.TemplateAssetDisk))
	ctx := client.Context()
	doomed := newDoomedAccount(t, client)

	platformOwner := tests.PlatformAdmin(client, models.PlatformOwner)
	platform := client.Create(factories.Workspace)
	client.Create(factories.Membership.For(&platform, "workspace").For(&platformOwner, "user"))
	check(model.Create(ctx, &models.Contact{WorkspaceID: platform.ID, Email: doomed.user.Email}))

	client.CommandArgs([]string{"user:delete", "--force", doomed.user.Email}).
		AssertSuccessful().
		AssertOutputContains(doomed.owned.Name).
		AssertErrorOutputContains("Deleted " + doomed.user.Email)

	client.AssertDatabaseMissing("users", db.Values{"id": doomed.user.ID})
	client.AssertDatabaseMissing("workspaces", db.Values{"id": doomed.owned.ID})
	for _, table := range []string{"contacts", "contact_lists", "contact_imports", "template_assets", "aws_connections", "connection_regions", "identities", "memberships"} {
		client.AssertDatabaseMissing(table, db.Values{"workspace_id": doomed.owned.ID})
	}
	client.AssertDatabaseCount("provision_steps", 0)
	client.AssertDatabaseMissing("sessions", db.Values{"user_id": doomed.user.ID})
	client.AssertDatabaseMissing("audit_logs", db.Values{"actor_id": doomed.user.ID})
	client.AssertDatabaseHas("audit_logs", db.Values{"workspace_id": doomed.shared.ID, "action": "template.created", "actor_id": nil})
	client.AssertDatabaseMissing("contacts", db.Values{"workspace_id": platform.ID, "email": doomed.user.Email})
	client.Disk(models.TemplateAssetDisk).AssertMissing(doomed.assetPath)
	client.Disk("local").AssertMissing(doomed.importPath)

	client.AssertDatabaseHas("users", db.Values{"id": doomed.member.ID})
	client.AssertDatabaseHas("workspaces", db.Values{"id": doomed.shared.ID})
	client.AssertDatabaseHas("memberships", db.Values{"workspace_id": doomed.shared.ID, "user_id": doomed.otherOwner.ID})
	client.AssertDatabaseMissing("memberships", db.Values{"user_id": doomed.user.ID})
}

func TestDeletingAnAccountReportsAFileItCouldNotDelete(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(), laraveltest.FakeDisk(models.TemplateAssetDisk))
	ctx := client.Context()
	doomed := newDoomedAccount(t, client)
	stuck := models.TemplateAsset{WorkspaceID: doomed.owned.ID, Path: "template-assets/folder", Filename: "folder", ContentType: "image/png", SHA256: "def"}
	check(model.Create(ctx, &stuck))
	check(storage.Use(models.TemplateAssetDisk).Put(ctx, stuck.Path+"/inside.png", []byte("png")))

	plan := must(actions.PlanAccountDeletion(ctx, doomed.user))
	failed := must(plan.Delete(ctx))

	if len(failed) != 1 || failed[0] != (actions.StoredFile{Disk: models.TemplateAssetDisk, Path: stuck.Path}) {
		t.Fatalf("expected only %s to fail, got %v", stuck.Path, failed)
	}
	client.AssertDatabaseMissing("users", db.Values{"id": doomed.user.ID})
	client.Disk(models.TemplateAssetDisk).AssertMissing(doomed.assetPath)
	client.Disk("local").AssertMissing(doomed.importPath)
}

func TestDeletingAnAccountShowsThePlanAndAsksFirst(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk(), laraveltest.FakeDisk(models.TemplateAssetDisk))
	doomed := newDoomedAccount(t, client)
	question := "Delete " + doomed.user.Email + " and everything listed above? This can't be undone."

	client.CommandArgs([]string{"user:delete", "--dry-run", doomed.user.Email}).
		AssertSuccessful().
		AssertOutputContains(doomed.owned.Name).
		AssertOutputContains("Workspace kept, user removed: " + doomed.shared.Name).
		AssertOutputContains("Stored files deleted: 2").
		AssertErrorOutputContains("Dry run")
	client.CommandArgs([]string{"user:delete", doomed.user.Email}, laraveltest.Answer(question, "no")).AssertFailed()
	client.CommandArgs([]string{"user:delete", doomed.user.Email}).AssertFailed()
	client.AssertDatabaseHas("users", db.Values{"id": doomed.user.ID})
	client.AssertDatabaseHas("workspaces", db.Values{"id": doomed.owned.ID})
	client.Disk(models.TemplateAssetDisk).AssertExists(doomed.assetPath)

	client.CommandArgs([]string{"user:delete", doomed.user.Email}, laraveltest.Answer(question, "yes")).AssertSuccessful()
	client.AssertDatabaseMissing("users", db.Values{"id": doomed.user.ID})
}

func TestAccountsThatCantBeDeletedYet(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	platformOwner := tests.PlatformAdmin(client, models.PlatformOwner)
	client.CommandArgs([]string{"user:delete", "--force", platformOwner.Email}).
		AssertFailed().
		AssertErrorOutputContains("owns the platform")
	client.AssertDatabaseHas("users", db.Values{"id": platformOwner.ID})

	customer, workspace := tests.Member(client, models.Owner)
	check(model.Create(ctx, &models.BillingSubscription{
		WorkspaceID: workspace.ID, Plan: models.PlanSend, Interval: models.Monthly, Status: models.SubscriptionActive,
		CreemSubscriptionID: new("sub_123"), ProductID: "prod_send",
	}))
	client.CommandArgs([]string{"user:delete", "--force", customer.Email}).
		AssertFailed().
		AssertErrorOutputContains("Cancel it in Creem first")
	client.AssertDatabaseHas("workspaces", db.Values{"id": workspace.ID})

	client.CommandArgs([]string{"user:delete", "--force", "nobody@example.com"}).
		AssertFailed().
		AssertErrorOutputContains("No user logs in as nobody@example.com")
}

func TestDeletingAnAccountErasesItsCampaigns(t *testing.T) {
	client := tests.New(t)
	setup := setupCampaign(client)
	campaign := setup.sending(client, "gus@example.com")
	client.AssertDatabaseHas("campaign_recipients", db.Values{"campaign_id": campaign.ID})

	client.CommandArgs([]string{"user:delete", "--force", setup.owner.Email}).AssertSuccessful()

	client.AssertDatabaseMissing("campaigns", db.Values{"id": campaign.ID})
	for _, table := range []string{"campaign_recipients", "messages", "templates", "template_versions", "suppressions", "consent_records"} {
		client.AssertDatabaseMissing(table, db.Values{"workspace_id": setup.workspace.ID})
	}
}
