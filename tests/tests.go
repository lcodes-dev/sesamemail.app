package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/aws/fake"
	"app/bootstrap"
	"app/services"
)

// New builds the app for one test. Each test has its own app and database transaction, so tests run in parallel.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	if t, ok := t.(*testing.T); ok {
		t.Parallel()
	}

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                      "testing",
			"APP_DEBUG":                    "true",
			"APP_URL":                      "http://localhost:8080",
			"AWS_DRIVER":                   "fake",
			"AWS_REGION":                   "eu-west-1",
			"AWS_TEMPLATE_BUCKET":          "",
			"AWS_PROFILE":                  "",
			"AWS_ONBOARDING_TOPIC":         services.DefaultOnboardingTopic,
			"SESAME_AWS_ACCESS_KEY_ID":     "",
			"SESAME_AWS_SECRET_ACCESS_KEY": "",
			"SAAS_ENABLED":                 "false",
			"BILLING":                      "",
			"PLANS_COMING_SOON":            "",
			"ADMIN_EMAIL":                  "",
			"BCRYPT_ROUNDS":                "4",
			"BROADCAST_CONNECTION":         "discard",
			"CACHE_STORE":                  "memory",
			"FEATURE_STORE":                "memory",
			"INERTIA_SSR":                  "false",
			"MAIL_MAILER":                  "log",
			"MAIL_FROM_ADDRESS":            "",
			"OTEL_SDK_DISABLED":            "true",
			"QUEUE_CONNECTION":             "sync",
			"SEARCH_ENGINE":                "database",
			"SESAME_NEWSLETTER_LIST":       "Sesame Mail Newsletter",
			"SESAME_NEWSLETTER_FROM":       "contact@sesamemail.app",
			"SESSION_DRIVER":               "memory",
			"SMS_SENDER":                   "log",
			"WORKFLOW_STORE":               "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}

// FakeAWS is the in-process AWS the test's application talks to.
func FakeAWS(client *laraveltest.Client) *fake.AWS {
	driver, err := services.From(client.Context()).AWS()
	if err != nil {
		panic(err)
	}

	return driver.(*fake.AWS)
}
