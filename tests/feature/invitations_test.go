package feature_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

// invite invites email to a new workspace, and returns the link from the email as a path the client can open.
func invite(client *laraveltest.Client, emails *mailtest.Fake, email string) (models.Workspace, string) {
	workspace := client.Create(factories.Workspace)
	inviter := client.Create(factories.User, func(user *models.User) { user.Name = "Giulia Rossi" })

	_, _, err := actions.Invite(client.Context(), &workspace, email, models.Member, &inviter)
	check(err)

	return workspace, lastInvitation(emails)
}

func lastInvitation(emails *mailtest.Fake) string {
	queued := emails.Queued[mails.Invitation]()

	return must(url.Parse(queued[len(queued)-1].Mailable.URL)).Path
}

func expireInvitations(client *laraveltest.Client) {
	must(model.Query[models.Membership]().
		WhereEq("status", models.MembershipInvited).
		Update(client.Context(), db.Values{"invited_at": client.Now().Add(-8 * 24 * time.Hour)}))
}

func TestNewPeopleFinishTheirAccountWhenAccepting(t *testing.T) {
	client := tests.New(t)
	workspace, link := invite(client, mailtest.New(client), "New.Person@example.com")

	client.Get(link).
		AssertOK().
		AssertInertia("Invitation").
		AssertProp("email", "new.person@example.com").
		AssertProp("role", "member").
		AssertProp("inviter", "Giulia Rossi").
		AssertProp("new_account", true)

	client.Post(link, url.Values{"name": {"New Person"}, "password": {"short"}}).AssertInvalid("password")
	client.Post(link, url.Values{"name": {"New Person"}, "password": {"correct horse battery"}}).
		AssertRedirect("/w/" + workspace.Slug + "/overview")

	user := must(model.Query[models.User]().WhereEq("email", "new.person@example.com").First(client.Context()))
	if user.Name != "New Person" || user.EmailVerifiedAt == nil {
		t.Errorf("user = %+v", user)
	}
	if role := must(models.RoleOf(client.Context(), workspace.ID, user.ID)); role != models.Member {
		t.Errorf("role = %q", role)
	}

	client.Get(link).AssertNotFound()
}

func TestExistingUsersAcceptWithTheirPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	workspace, link := invite(client, mailtest.New(client), user.Email)

	client.Get(link).AssertProp("new_account", false)

	client.PostJSON(link, map[string]any{"password": "wrong"}).AssertInvalid("email")

	client.Post(link, url.Values{"password": {"password"}}).
		AssertRedirect("/w/" + workspace.Slug + "/overview").
		AssertAuthenticatedAs(&user)
}

func TestInvitationsExpireAfterAWeek(t *testing.T) {
	client := tests.New(t)
	_, link := invite(client, mailtest.New(client), "late@example.com")

	expireInvitations(client)

	client.Get(link).AssertNotFound()
}

func TestUnknownTokensAreNotFound(t *testing.T) {
	tests.New(t).Get("/invitations/not-a-token").AssertNotFound()
}

func TestExpiredInvitationsCanBeSentAgain(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	workspace, _ := invite(client, emails, "late@example.com")
	expireInvitations(client)

	inviter := client.Create(factories.User)
	_, _, err := actions.Invite(client.Context(), &workspace, "late@example.com", models.Owner, &inviter)
	check(err)

	client.Get(lastInvitation(emails)).AssertOK()
	client.AssertDatabaseCount("memberships", 1)
}

func TestMembersCannotBeInvitedAgain(t *testing.T) {
	client := tests.New(t)
	membership := client.Create(factories.Membership)
	workspace := must(model.Find[models.Workspace](client.Context(), membership.WorkspaceID))
	user := must(model.Find[models.User](client.Context(), membership.UserID))

	_, _, err := actions.Invite(client.Context(), &workspace, user.Email, models.Member, &user)
	if _, invalid := errors.AsType[*web.InputError](err); !invalid {
		t.Errorf("err = %v, want a validation error", err)
	}
}
