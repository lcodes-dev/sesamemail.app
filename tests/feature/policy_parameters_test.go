package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestSeededParametersAreTyped(t *testing.T) {
	ctx := tests.New(t).Context()

	if got, _ := models.Policy[int](ctx, "send.max_recipients"); got != 50 {
		t.Errorf("max recipients = %d", got)
	}
	if got, _ := models.Policy[float64](ctx, "guardrail.bounce_rate_pause"); got != 0.05 {
		t.Errorf("bounce rate pause = %v", got)
	}
	if got, _ := models.Policy[string](ctx, "tenant.reputation_policy"); got != "standard" {
		t.Errorf("reputation policy = %q", got)
	}
}

func TestUnknownParametersAreAnError(t *testing.T) {
	if _, err := models.Policy[int](tests.New(t).Context(), "send.nope"); err == nil {
		t.Error("expected an error")
	}
}

func TestPrivateWebhookTargetsAreAllowedWhenSelfHosting(t *testing.T) {
	if allowed, err := models.Policy[bool](tests.New(t).Context(), "webhooks.allow_private_targets"); !allowed || err != nil {
		t.Errorf("allowed = %v, %v", allowed, err)
	}
}

func TestPrivateWebhookTargetsAreRefusedWithSaas(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SAAS_ENABLED": "true"}))

	if allowed, err := models.Policy[bool](client.Context(), "webhooks.allow_private_targets"); allowed || err != nil {
		t.Errorf("allowed = %v, %v", allowed, err)
	}
}

func TestAuditEntriesRedactSecrets(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	entry, err := models.Audit{
		ActorType:  models.ActorUser,
		ActorID:    &user.ID,
		Action:     "user.updated",
		TargetType: "user",
		TargetID:   user.ID.String(),
		Summary: map[string]any{
			"email":    "a@example.com",
			"password": "hunter2",
			"nested":   []any{map[string]any{"secret_access_key": "abc"}},
		},
	}.Record(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	stored, err := model.Find[models.AuditLog](client.Context(), entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	summary := stored.Summary.V
	if summary["email"] != "a@example.com" || summary["password"] != "[redacted]" {
		t.Errorf("summary = %v", summary)
	}
	if nested := summary["nested"].([]any)[0].(map[string]any); nested["secret_access_key"] != "[redacted]" {
		t.Errorf("nested = %v", nested)
	}
}
