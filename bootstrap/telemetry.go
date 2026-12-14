package bootstrap

import (
	"context"
	"html/template"
	"log/slog"
	"time"

	"github.com/getsentry/sentry-go"

	"go.laravel.com/config"
	"go.laravel.com/log"
	"go.laravel.com/web"
)

// telemetry reports to Rybbit and Bugsink (a Sentry-compatible tracker) from production only, so
// local runs and tests never send anything.
type telemetry struct {
	production bool
	dsn        string
}

// start runs as the log handler because Laravel builds the logger first, before anything can fail.
func (t *telemetry) start(next slog.Handler, env *config.Env) (slog.Handler, error) {
	t.production = config.Environment(env.String("APP_ENV", string(config.Production))) == config.Production
	if t.production {
		t.dsn = env.String("SENTRY_DSN", "")
	}
	if !t.production || t.dsn == "" {
		return next, nil
	}

	transport := sentry.NewHTTPSyncTransport()
	transport.Timeout = 3 * time.Second

	return next, sentry.Init(sentry.ClientOptions{
		Dsn:         t.dsn,
		Environment: env.String("APP_ENV", string(config.Production)),
		Transport:   transport,
	})
}

func (t *telemetry) viewFuncs(context.Context) template.FuncMap {
	return template.FuncMap{
		"analytics": func() bool { return t.production },
		"sentryDSN": func() string { return t.dsn },
	}
}

func (t *telemetry) reportError(ctx context.Context, err error) {
	if t.dsn == "" {
		return
	}
	sentry.WithScope(func(scope *sentry.Scope) {
		if id := web.RequestID(ctx); id != "" {
			scope.SetTag("request_id", id)
		}
		for _, attr := range log.Attrs(ctx) {
			scope.SetTag(attr.Key, attr.Value.String())
		}

		sentry.CaptureException(err)
	})
}
