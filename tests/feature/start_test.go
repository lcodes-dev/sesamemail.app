package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

func TestStartLeavesLaravelCloudToItsOwnProcesses(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"LARAVEL_CLOUD": "true"}))

	client.Command("start").AssertFailed().AssertErrorOutputContains("Laravel Cloud runs")
}

func TestWebhooksArePointedAgainOnlyWhenAppURLChanges(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	tests.SendingRegion(client, &workspace, "eu-west-1")

	client.Command("aws:sync-webhooks --if-changed").AssertSuccessful().AssertOutputContains("Events  eu-west-1")
	client.Command("aws:sync-webhooks --if-changed").AssertSuccessful().AssertNoOutput()
	client.Command("aws:sync-webhooks").AssertSuccessful().AssertOutputContains("Events  eu-west-1")
}

func TestSetupLeavesLaravelCloudAlone(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"LARAVEL_CLOUD": "true"}))

	client.Command("setup --domain mail.example.com").AssertFailed().AssertErrorOutputContains("Laravel Cloud runs Sesame itself")
}
