package accounts

import (
	"log/slog"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
)

type Setup struct{}

type SetupQuery struct {
	Code string `json:"code"`
}

type CompleteSetup struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Email     string `json:"email" transform:"lowercase"`
	Password  string `json:"password"`
	Workspace string `json:"workspace"`
	Region    string `json:"region"`
}

func (f *CompleteSetup) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
		rule.Field(&f.Workspace, rule.Max(80)),
		rule.Field(&f.Region, rule.In(services.Sesame{}.OfferedRegions()...)).Label("region"),
	)
}

func (Setup) Create(r *web.Request) *web.Response {
	query, err := r.Query[SetupQuery]()
	if err != nil {
		return web.Fail(err)
	}
	unlocked, err := actions.SetupUnlocked(r, query.Code)
	if err != nil {
		return web.Fail(err)
	}
	if !unlocked {
		return inertia.Render("Setup", inertia.Props{"locked": true})
	}

	sesame := services.From(r).Sesame
	account, err := actions.ServerAwsAccount(r)
	if err != nil {
		slog.WarnContext(r, "couldn't check the server's own AWS credentials", "error", err)
	}

	return inertia.Render("Setup", inertia.Props{
		"locked":      false,
		"code":        query.Code,
		"regions":     sesame.OfferedRegions(),
		"region":      sesame.AwsRegion,
		"aws_account": account,
	})
}

func (Setup) Store(r *web.Request) *web.Response {
	form, err := r.Validate[CompleteSetup]()
	if err != nil {
		return web.Fail(err)
	}
	unlocked, err := actions.SetupUnlocked(r, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if !unlocked {
		return web.Invalid("code", "This setup link has expired. Get a new one with `docker compose exec sesame sesame setup:link`.")
	}

	user, err := actions.CompleteSetup(r, actions.FirstAdmin{
		Name:      form.Name,
		Email:     form.Email,
		Password:  form.Password,
		Workspace: form.Workspace,
		Region:    form.Region,
	})
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Abort(http.StatusNotFound)
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	if services.From(r).Sesame.SaasEnabled {
		return web.RedirectRoute("overview")
	}

	workspace, err := models.PlatformWorkspace(r)
	if err != nil || workspace == nil {
		return web.RedirectRoute("overview")
	}
	connected, err := actions.ConnectServerAws(r, workspace, user, r.IP())
	if err != nil {
		slog.WarnContext(r, "couldn't connect the server's own AWS credentials", "error", err)
	}
	if connected {
		return web.RedirectRoute("dashboard.show", "workspace", workspace)
	}

	return web.RedirectRoute("aws-connections.create", "workspace", workspace)
}
