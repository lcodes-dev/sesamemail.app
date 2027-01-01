package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// ApiKeyUsage is an API key's requests and errors over the last 30 days.
type ApiKeyUsage struct {
	Requests30d int64 `json:"requests_30d"`
	Errors30d   int64 `json:"errors_30d"`
}

// ApiKeySummary is an API key with its last 30 days of requests and errors.
type ApiKeySummary struct {
	ApiKey
	Requests30d int64 `json:"requests_30d"`
	Errors30d   int64 `json:"errors_30d"`
}

// ApiKeyFailure is one failed request made with an API key.
type ApiKeyFailure struct {
	ID           uuid.UUID `json:"id"`
	WorkspaceID  uuid.UUID `json:"workspace_id"`
	ApiKeyID     uuid.UUID `json:"api_key_id"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	Status       int       `json:"status"`
	ErrorCode    *string   `json:"error_code"`
	ErrorMessage *string   `json:"error_message"`
	DurationMs   int       `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
}

// ApiKeyFailureRow is a failed request with the name of the key that made it.
type ApiKeyFailureRow struct {
	ApiKeyFailure
	KeyName string `json:"key_name"`
}

// RecordApiKeyUsage counts a request and, when it failed, keeps what went wrong.
func RecordApiKeyUsage(ctx context.Context, workspaceID, apiKeyID uuid.UUID, method, path string, status, durationMs int, errorCode, errorMessage string) error {
	now := date.Now(ctx).UTC()
	failed := status >= 400
	errors := 0
	if failed {
		errors = 1
	}

	_, err := db.Table("api_key_usage_daily").UpsertSet(ctx,
		[]db.Values{{"api_key_id": apiKeyID, "day": date.Of(now), "requests": 1, "errors": errors}},
		[]string{"api_key_id", "day"},
		db.Values{
			"requests": db.Raw("api_key_usage_daily.requests + 1"),
			"errors":   db.Raw("api_key_usage_daily.errors + ?", errors),
		},
	)
	if err != nil || !failed {
		return err
	}

	failure := ApiKeyFailure{
		WorkspaceID:  workspaceID,
		ApiKeyID:     apiKeyID,
		Method:       method,
		Path:         path,
		Status:       status,
		ErrorCode:    OptionalString(errorCode),
		ErrorMessage: OptionalString(errorMessage),
		DurationMs:   durationMs,
		CreatedAt:    now,
	}

	return model.Create(ctx, &failure)
}

// ApiKeyUsageSummary totals each of a workspace's API keys over the last 30 days.
func ApiKeyUsageSummary(ctx context.Context, workspaceID uuid.UUID) (map[uuid.UUID]ApiKeyUsage, error) {
	rows, err := db.Select[struct {
		ApiKeyID    uuid.UUID `db:"api_key_id"`
		Requests30d int64     `db:"requests_30d"`
		Errors30d   int64     `db:"errors_30d"`
	}](ctx, `
		select usage.api_key_id,
		       sum(usage.requests)::bigint as requests_30d,
		       sum(usage.errors)::bigint as errors_30d
		from api_key_usage_daily usage
		join api_keys on api_keys.id = usage.api_key_id
		where api_keys.workspace_id = ? and usage.day >= ?
		group by usage.api_key_id`, workspaceID, date.Of(date.Now(ctx).UTC()).AddDays(-29))
	if err != nil {
		return nil, err
	}

	summary := make(map[uuid.UUID]ApiKeyUsage, len(rows))
	for _, row := range rows {
		summary[row.ApiKeyID] = ApiKeyUsage{Requests30d: row.Requests30d, Errors30d: row.Errors30d}
	}

	return summary, nil
}

// RecentApiKeyFailures lists the latest failed requests made with a workspace's API keys.
func RecentApiKeyFailures(ctx context.Context, workspaceID uuid.UUID, limit int) ([]ApiKeyFailureRow, error) {
	return db.Select[ApiKeyFailureRow](ctx, `
		select failures.id, failures.workspace_id, failures.api_key_id, failures.method, failures.path,
		       failures.status, failures.error_code, failures.error_message, failures.duration_ms,
		       failures.created_at, api_keys.name as key_name
		from api_key_failures failures
		join api_keys on api_keys.id = failures.api_key_id
		where failures.workspace_id = ?
		order by failures.created_at desc, failures.id desc
		limit ?`, workspaceID, limit)
}

// PruneApiKeyUsage drops daily counts older than 90 days and keeps only the latest 100 failures per key.
func PruneApiKeyUsage(ctx context.Context) error {
	day := date.Of(date.Now(ctx).UTC()).AddDays(-90)
	if _, err := db.Table("api_key_usage_daily").Where("day", "<", day).Delete(ctx); err != nil {
		return err
	}

	_, err := db.Table("api_key_failures").WhereRaw(`id in (
		select id from (
			select id, row_number() over (partition by api_key_id order by created_at desc, id desc) as n
			from api_key_failures
		) ranked
		where n > 100
	)`).Delete(ctx)

	return err
}
