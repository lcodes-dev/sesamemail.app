package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestAProxyMaySendTheDomainInXForwardedHost(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV":         "production",
		"APP_URL":         "https://mail.example.com",
		"TRUSTED_PROXIES": "*",
	}))

	client.
		WithHeader("X-Forwarded-Host", "mail.example.com").
		WithHeader("X-Forwarded-Proto", "https").
		Get("http://127.0.0.1:8000/login").
		AssertRedirect("https://mail.example.com/setup")
}
