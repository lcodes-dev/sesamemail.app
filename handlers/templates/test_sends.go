package templates

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type TestSends struct{}

// Store sends the draft to the member, as the typical contact, through the same pipeline as every other send.
func (TestSends) Store(r *web.Request) *web.Response {
	workspace, template, err := templateFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	toast := "Test sent to " + user.Email + "."
	if reason, err := send(r, &workspace, &template, user); err != nil {
		return web.Fail(err)
	} else if reason != "" {
		toast = "The test wasn't sent: " + reason
	}
	inertia.Flash(r, "toast", toast)

	return web.RedirectRoute("templates.show", "workspace", &workspace, "template", &template)
}

// send returns why the test wasn't sent, or "" once it was.
func send(ctx context.Context, workspace *models.Workspace, template *models.Template, user *models.User) (string, error) {
	identity, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("receiving", false).WhereEq("status", models.IdentityVerified).Oldest("created_at").First(ctx)
	if db.IsNotFound(err) {
		return "verify a sender first.", nil
	} else if err != nil {
		return "", err
	}
	if template.DraftVersionID == nil {
		return "the template has no version yet.", nil
	}
	draft, err := actions.CurrentDraft(ctx, template)
	if err != nil {
		return "", err
	}
	vars, err := actions.SampleVars(ctx, workspace)
	if err != nil {
		return "", err
	}
	rendered, err := actions.RenderVersion(&draft, vars)
	if err != nil {
		return err.Error(), nil
	}

	return actions.SendTestEmail(ctx, workspace, &identity, "", user.Email, "[Test] "+rendered.Subject, &rendered.HTML, rendered.Text)
}
