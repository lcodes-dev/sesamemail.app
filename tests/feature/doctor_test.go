package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestDoctorOnAFreshInstallPointsToSetup(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://mail.example.com"}))

	client.Command("doctor").
		AssertSuccessful().
		AssertOutputContains("✓ APP_URL is https://mail.example.com").
		AssertOutputContains("Nobody has set Sesame up yet. Open https://mail.example.com to create the owner account")
}

func TestDoctorFailsWithoutHttpsOrAws(t *testing.T) {
	client := tests.New(t)
	platformWorkspace(client)

	client.Command("doctor").
		AssertFailed().
		AssertOutputContains("✗ APP_URL is http://localhost:8080").
		AssertOutputContains("has no AWS account connected")
}

func TestDoctorPassesAWorkingInstall(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://mail.example.com", "MAIL_MAILER": "sesame"}))
	workspace := platformWorkspace(client)
	tests.VerifiedDomain(client, &workspace, "acme.io")

	client.Command("doctor").
		AssertSuccessful().
		AssertOutputContains("eu-west-1: sending in production").
		AssertOutputContains("AWS hasn't reported any delivery yet").
		AssertOutputContains("Sesame sends its own mail as sesame@acme.io").
		AssertOutputMissing("✗")
}
