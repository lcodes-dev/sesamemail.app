package feature_test

import (
	"context"
	"testing"

	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestEveryModelMatchesItsTable(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	for name, load := range map[string]func(context.Context) error{
		"api keys":            loads[models.ApiKey],
		"audit logs":          loads[models.AuditLog],
		"aws connections":     loads[models.AwsConnection],
		"connection regions":  loads[models.ConnectionRegion],
		"dns records":         loads[models.DnsRecord],
		"email events":        loads[models.EmailEvent],
		"identities":          loads[models.Identity],
		"inbound receipts":    loads[models.InboundReceipt],
		"limit requests":      loads[models.LimitRequest],
		"memberships":         loads[models.Membership],
		"messages":            loads[models.Message],
		"operator acceptance": loads[models.OperatorAcceptance],
		"policy parameters":   loads[models.PolicyParameter],
		"provision steps":     loads[models.ProvisionStep],
		"send attempts":       loads[models.SendAttempt],
		"senders":             loads[models.Sender],
		"suppressions":        loads[models.Suppression],
		"transient payloads":  loads[models.TransientPayload],
		"users":               loads[models.User],
		"webhooks":            loads[models.Webhook],
		"webhook deliveries":  loads[models.WebhookDelivery],
		"webhook secrets":     loads[models.WebhookSecret],
		"workspace regions":   loads[models.WorkspaceRegion],
		"workspaces":          loads[models.Workspace],
	} {
		if err := load(ctx); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func loads[T any](ctx context.Context) error {
	_, err := model.Query[T]().Get(ctx)
	return err
}
