package bootstrap

import (
	"net/http"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/middleware"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/mails"
	"app/models"
	"app/onboarding"
	"app/resources"
	"app/routes"
	"app/services"
	"app/ses/inbound"
	"app/ses/ingest"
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
			Health:    "/up",
		},
		LogHandler: telemetry.start,
		ViewFuncs:  telemetry.viewFuncs,
		Errors:     web.Errors{Render: renderError, Report: telemetry.reportError},
		Head: head.Config{
			Defaults: head.Head{
				ThemeColors: []head.ThemeColor{
					{Color: "#faf6f0", Media: head.Light},
					{Color: "#1c1815", Media: head.Dark},
				},
				Meta: map[string]string{
					"og:locale": "en_US",
				},
			},
			Errors: func(status int) head.Head {
				if status == http.StatusNotFound {
					return head.Head{
						Robots:      "noindex, follow",
						Description: "The page you are looking for could not be found.",
					}
				}

				return head.Head{Robots: "noindex, follow"}
			},
		},
		Password: rule.Password.Min(12),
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
		Jobs:      jobs.All,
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
			s := services.New(env, app)
			s.SendMessageJob = func(id uuid.UUID) any { return jobs.SendMessage{MessageID: id} }

			return s
		}),
	}
}

// servesDefaultQueue runs the SQS ticks on the workers of the default queue only, so the send workers only send.
func servesDefaultQueue(host laravel.Host) bool {
	return host.IsWorker() && slices.Contains(host.Queues, "default")
}
