package models

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/services"
)

// PolicyParameter is a platform-wide setting an operator can tune without a deploy.
type PolicyParameter struct {
	ID          string                   `json:"key" db:"key"`
	Value       db.JSON[json.RawMessage] `json:"value"`
	Description string                   `json:"description"`
	UpdatedAt   *time.Time               `json:"updated_at"`
	UpdatedBy   *uuid.UUID               `json:"updated_by"`
}

var storedParameter = laravel.OnceFor(func(ctx context.Context, key string) (json.RawMessage, error) {
	parameter, err := model.Find[PolicyParameter](ctx, key)
	if db.IsNotFound(err) {
		return installDefault(ctx, key)
	}

	return parameter.Value.V, err
})

// Policy reads a policy parameter as T.
func Policy[T any](ctx context.Context, key string) (T, error) {
	var value T

	raw, err := storedParameter(ctx, key)
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("policy parameter %s: %w", key, err)
	}

	return value, nil
}

func installDefault(ctx context.Context, key string) (json.RawMessage, error) {
	switch key {
	case "webhooks.allow_private_targets":
		return json.Marshal(!services.From(ctx).Sesame.SaasEnabled)
	}

	return nil, fmt.Errorf("unknown policy parameter %s", key)
}
