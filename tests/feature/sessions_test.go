package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestUsersLogInWithTheirPassword(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {strings.ToUpper(user.Email)}, "password": {"password"}}).
		AssertRedirect("/overview").
		AssertAuthenticatedAs(&user)
}

func TestAWrongPasswordIsRefused(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.PostJSON("/login", map[string]any{"email": user.Email, "password": "nope"}).
		AssertInvalid("email").
		AssertGuest()
}

func TestFailedLoginsAreThrottledPerAccount(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	other := client.Create(factories.User)

	for range 5 {
		client.PostJSON("/login", map[string]any{"email": user.Email, "password": "nope"})
	}

	client.PostJSON("/login", map[string]any{"email": user.Email, "password": "password"}).
		AssertTooManyRequests().
		AssertGuest()

	client.PostJSON("/login", map[string]any{"email": other.Email, "password": "password"}).AssertRedirect("/overview")
}

func TestFailedLoginsAreCountedAcrossAnIPv6Network(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	for i := range 5 {
		client.WithIP(fmt.Sprintf("2001:db8:1:1::%d", i+1)).
			PostJSON("/login", map[string]any{"email": user.Email, "password": "nope"})
	}

	client.WithIP("2001:db8:1:1::99").
		PostJSON("/login", map[string]any{"email": user.Email, "password": "password"}).
		AssertTooManyRequests()
	client.WithIP("2001:db8:1:2::1").
		PostJSON("/login", map[string]any{"email": user.Email, "password": "password"}).
		AssertRedirect("/overview")
}

func TestTheLoginPageLeadsToSetupOnAFreshInstall(t *testing.T) {
	client := tests.New(t)

	client.Get("/login").AssertRedirect("/setup")

	client.Create(factories.User)
	client.Get("/login").AssertOK().AssertInertia("auth/Login")
}

func TestGuestsAreSentToLogIn(t *testing.T) {
	tests.New(t).Get("/").AssertRedirect("/login")
}

func TestUsersLogOut(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Delete("/logout").AssertRedirect("/login").AssertGuest()
}
