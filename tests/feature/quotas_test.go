package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/aws"
	"app/models"
	"app/ses/sending"
	"app/tests"
)

func TestRegionsPickUpWhatSESCountedAsSent(t *testing.T) {
	client := tests.New(t)
	_, workspace := tests.Member(client, models.Owner)
	region := tests.SendingRegion(client, &workspace, "eu-west-1")
	check(model.Update(client.Context(), &region, db.Values{"status": models.RegionSandbox, "max_24h": 200}))
	target := aws.Target{Connection: region.AwsConnectionID, Region: "eu-west-1"}
	email := aws.OutgoingEmail{
		From:             "hello@acme.io",
		To:               []string{"ada@example.com", "grace@example.com"},
		Subject:          "Hi",
		Text:             new("Hello"),
		ConfigurationSet: "sesame-acme",
	}
	if outcome := must(tests.FakeAWS(client).SendEmail(client.Context(), target, email)); outcome.Kind != aws.Accepted {
		t.Fatalf("send = %v", outcome.Kind)
	}

	check(sending.RefreshQuotas(client.Context()))

	region = must(model.Find[models.ConnectionRegion](client.Context(), region.ID))
	if region.Sent24h != 2 || region.Max24h != 50_000 || region.Status != models.RegionProduction || region.QuotaCheckedAt == nil {
		t.Errorf("region = sent %v, max %v, %s, checked %v", region.Sent24h, region.Max24h, region.Status, region.QuotaCheckedAt)
	}
}
