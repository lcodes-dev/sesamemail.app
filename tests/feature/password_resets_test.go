package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/tests"
)

func TestUsersResetAForgottenPassword(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertRedirect("/")

	emails.AssertQueued(func(_ mails.ResetPassword, email mail.QueuedEmail) bool { return email.HasTo(user.Email) })
	link := must(url.Parse(emails.Queued[mails.ResetPassword]()[0].Mailable.URL))
	token := strings.TrimPrefix(link.Path, "/reset-password/")

	client.Get(link.RequestURI()).AssertOK().AssertProp("expired", false)

	client.Post("/reset-password", url.Values{
		"token":                 {token},
		"email":                 {user.Email},
		"password":              {"a new password"},
		"password_confirmation": {"a new password"},
	}).AssertRedirect("/overview").AssertAuthenticatedAs(&user)

	client.NewBrowser().PostJSON("/login", map[string]any{"email": user.Email, "password": "a new password"}).AssertRedirect("/overview")
}

func TestUnknownEmailsGetTheSameAnswer(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.Post("/forgot-password", url.Values{"email": {"nobody@example.com"}}).AssertRedirect("/")

	emails.AssertNothingSent()
}

func TestTheResetLinkCommandPrintsALinkThatWorksOnce(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	result := client.Command("user:reset-link " + user.Email).AssertSuccessful()
	link := strings.TrimSpace(result.Stdout)

	client.Get(link).AssertOK().AssertProp("expired", false).AssertProp("email", user.Email)

	form := url.Values{"password": {"a new password"}, "password_confirmation": {"a new password"}}
	client.Post(link, form).AssertRedirect("/overview").AssertAuthenticatedAs(&user)
	client.NewBrowser().Post(link, form).AssertForbidden()
}

func TestTheResetLinkCommandReportsUnknownUsers(t *testing.T) {
	tests.New(t).Command("user:reset-link nobody@example.com").AssertExitCode(1)
}

func TestPasswordResetRequestsAreThrottled(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	user := client.Create(factories.User)

	for range 5 {
		client.WithoutRedirects().Post("/forgot-password", url.Values{"email": {user.Email}}).AssertStatus(http.StatusFound)
	}
	client.Post("/forgot-password", url.Values{"email": {user.Email}}).AssertTooManyRequests()
}
