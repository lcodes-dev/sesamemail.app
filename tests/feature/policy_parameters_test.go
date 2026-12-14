package feature_test

import (
	"testing"

	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestSeededParametersAreTyped(t *testing.T) {
	ctx := tests.New(t).Context()

	if got, _ := models.Policy[int](ctx, models.PolicySendMaxRecipients); got != 50 {
		t.Errorf("max recipients = %d", got)
	}
	if got, _ := models.Policy[float64](ctx, models.PolicyGuardrailBounceRatePause); got != 0.05 {
		t.Errorf("bounce rate pause = %v", got)
	}
	if got, _ := models.Policy[string](ctx, models.PolicyKey("signup.mode")); got != "open" {
		t.Errorf("signup mode = %q", got)
	}
}

func TestUnknownParametersAreAnError(t *testing.T) {
	if _, err := models.Policy[int](tests.New(t).Context(), models.PolicyKey("send.nope")); err == nil {
		t.Error("expected an error")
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
