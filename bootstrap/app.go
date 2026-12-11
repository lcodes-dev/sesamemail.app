package bootstrap

import (
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/middleware"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/audience"
	"app/aws/limiter"
	"app/aws/onboarding"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/ses/inbound"
	"app/ses/ingest"
	"app/webhooks"
	"app/workflows"
)

func Options() laravel.Options {
	smtp := &mails.SMTP{}
	telemetry := &telemetry{}

	return laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			*smtp = mails.SMTPFrom(env)
			if bucket := env.String("AWS_TEMPLATE_BUCKET", ""); bucket != "" {
				cfg.Filesystems.Disks["aws_templates"] = config.S3Disk{
					Bucket: bucket,
					Region: env.String("AWS_ONBOARDING_REGION", "us-east-1"),
				}
			}
		},
		Mailers: map[string]mail.Transport{"smtp": smtp},
		Routes: laravel.Routes{
			Web:       routes.Web,
			API:       routes.API,
			APIPrefix: "/v1",
			Bare:      routes.Bare,
			Channels:  routes.Channels,
			Health:    "/up",
		},
		LogHandler: telemetry.start,
		ViewFuncs:  telemetry.viewFuncs,
		Errors:     web.Errors{Render: renderError, Report: reportError},
		Password:   rule.Password.Min(12),
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Replace(middleware.HandleCORS{Paths: []string{"v1/*"}})
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Jobs:      []any{jobs.SendMessage{}, webhooks.DeliverWebhook{}, audience.SendConfirmation{}, audience.ImportContacts{}},
		Workflows: workflows.All,
		Ticks: []laravel.Tick{{
			Name:  "ses.ingest",
			Every: time.Second,
			When:  servesDefaultQueue,
			Run:   ingest.Poll,
		}, {
			Name:  "ses.inbound",
			Every: time.Second,
			When:  servesDefaultQueue,
			Run:   inbound.Poll,
		}, {
			Name:  "onboarding.ingest",
			Every: time.Second,
			When:  servesDefaultQueue,
			Run:   onboarding.Poll,
		}},

		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			return services.New(env, app, limiter.ControlPlane, models.CredentialsOf)
		}),
	}
}

// servesDefaultQueue runs the SQS ticks on the workers of the default queue only, so the send workers only send.
func servesDefaultQueue(host laravel.Host) bool {
	return host.IsWorker() && slices.Contains(host.Queues, "default")
}
