package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

const (
	analyticsScript = "rybbit.lcodes.dev/api/script.js"
	sentryDSN       = "https://public@bugsink.invalid/1"
)

func TestTestsNeverLoadAnalyticsOrErrorTracking(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SENTRY_DSN": sentryDSN}))

	client.Get("/docs/api").AssertOK().AssertDontSee(analyticsScript).AssertDontSee(sentryDSN)
}

func TestProductionPagesLoadAnalyticsAndErrorTracking(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "production", "APP_URL": "http://example.com", "SENTRY_DSN": sentryDSN}))

	client.Get("/docs/api").AssertOK().AssertSee(analyticsScript).AssertSee(sentryDSN)
}
