package templates

import (
	"errors"

	"go.laravel.com/auth"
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
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	template, err := model.Related[models.Template](&workspace, "templates").FromRoute(r, "template")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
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
func send(r *web.Request, workspace *models.Workspace, template *models.Template, user *models.User) (string, error) {
	identity, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("status", models.IdentityVerified).Oldest("created_at").First(r)
	if db.IsNotFound(err) {
		return "verify a sender first.", nil
	} else if err != nil {
		return "", err
	}
	if template.DraftVersionID == nil {
		return "the template has no version yet.", nil
	}
	draft, err := actions.CurrentDraft(r, template)
	if err != nil {
		return "", err
	}
	vars, err := actions.SampleVars(r, workspace)
	if err != nil {
		return "", err
	}
	rendered, err := actions.RenderVersion(&draft, vars)
	if err != nil {
		return err.Error(), nil
	}

	from := identity.Name
	if identity.Kind == models.DomainIdentity {
		from = "test@" + identity.Name
	}
	outgoing := actions.Outgoing{
		Payload: models.Payload{
			From:    from,
			To:      []string{user.Email},
			Subject: "[Test] " + rendered.Subject,
			HTML:    &rendered.HTML,
			Text:    rendered.Text,
		},
		Region: identity.Region,
	}
	if _, _, err := actions.Admit(r, workspace, actions.TestSend, outgoing, ""); err != nil {
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			return refused.Message, nil
		}
		return "", err
	}

	return "", nil
}
