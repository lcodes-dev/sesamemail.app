package bootstrap

import (
	"net/http"
	"slices"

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

	"app/actions"
	"app/automations"
	"app/campaigns"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/mailbox"
	"app/mails"
	"app/models"
	"app/onboarding"
	"app/resources"
	"app/routes"
	"app/services"
	"app/tracking"
	"app/webhooks"
	"app/workflows"
)

func Options() laravel.Options {
	smtp := &mails.SMTP{}
	system := &actions.SystemMail{}
	telemetry := &telemetry{}
	start := &commands.Start{}
	var proxies []string

	return laravel.Options{
		Configure: func(cfg *config.Config, env *config.Env) {
			applyDefaults(cfg, env, env.Bool("SAAS_ENABLED", false))
			useKeyFile(cfg)
			proxies = env.List("TRUSTED_PROXIES")
			*smtp = mails.SMTPFrom(env)
			*system = actions.SystemMail{From: env.String("MAIL_FROM_ADDRESS", "")}
			// Sesame's own AWS keys, when set, sign its mail and template uploads; the standard chain stays free for
			// the host's credentials, such as Laravel Cloud's managed queue.
			own := config.AWSCredentials{
				AccessKeyID:     env.String("SESAME_AWS_ACCESS_KEY_ID", ""),
				SecretAccessKey: env.String("SESAME_AWS_SECRET_ACCESS_KEY", ""),
			}
			if own.AccessKeyID != "" {
				cfg.Mail.SES.Credentials = own
			}
			if bucket := env.String("AWS_TEMPLATE_BUCKET", ""); bucket != "" {
				cfg.Filesystems.Disks["aws_templates"] = config.S3Disk{
					Bucket:      bucket,
					Region:      env.String("AWS_REGION", "eu-west-1"),
					Credentials: own,
				}
			}
		},
		Mailers: map[string]mail.Transport{"smtp": smtp, "sesame": system},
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
		Password: rule.Password.Min(8),
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Laravel Cloud trusts its own proxies; the Compose file trusts the reverse proxy in front with TRUSTED_PROXIES.
			switch {
			case len(proxies) > 0:
				m.TrustedProxies = proxies
			case cfg.App.Env == config.Local:
				// A tunnel such as ngrok ends TLS on this machine, and links signed for https only verify as https.
				m.TrustedProxies = []string{"127.0.0.1", "::1"}
			}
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

		Commands:  append([]laravel.Command{start, &commands.Doctor{Mail: system}}, commands.All...),
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      slices.Concat(jobs.All, []any{webhooks.Deliver{}, mailbox.Classify{}, campaigns.CheckSender{}, campaigns.FeedCampaign{}, actions.LaunchScheduledCampaign{}, actions.CheckLinks{}, actions.RecheckLinks{}, actions.PickWinner{}, actions.ReadFeed{}, actions.ReleaseScheduled{}, actions.PushSuppression{}, actions.RemoveSuppression{}, actions.SyncSuppressions{}, automations.Advance{}, tracking.Check{}, onboarding.RetryCallback{}}),
		Workflows: workflows.All,

		Services: laravel.BuildServices(func(env *config.Env, app *laravel.App) services.Services {
			start.App = app
			s := services.New(env, app)
			s.SendMessageJob = func(id uuid.UUID) any { return jobs.SendMessage{MessageID: id} }
			s.FeedCampaignJob = func(id uuid.UUID) any { return campaigns.FeedCampaign{CampaignID: id} }

			return s
		}),
	}
}
