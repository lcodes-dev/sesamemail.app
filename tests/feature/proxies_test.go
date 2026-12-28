package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/jobs"
	"app/models"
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

func TestASignedLinkWorksThroughALocalTunnelThatEndsTLS(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_ENV": "local", "APP_URL": "https://sesame.tunnel.example"}))
	queuetest.New(client)
	_, workspace := tests.Member(client, models.Owner)
	list := optInList(client, &workspace, "News")
	contact := joined(client, &list, "ana@example.com", false)
	link := must(jobs.ConfirmationURL(client.Context(), &contact, &list))

	client.
		WithIP("127.0.0.1").
		WithHeader("X-Forwarded-Proto", "https").
		Get(strings.Replace(link, "https://", "http://", 1)).
		AssertInertia("public/Confirmation")
}
