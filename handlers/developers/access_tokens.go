package developers

import (
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type AccessTokens struct{}

type CreateAccessToken struct {
	Name              string `json:"name"`
	ThisWorkspaceOnly bool   `json:"this_workspace_only"`
	CanEdit           bool   `json:"can_edit"`
}

func (f *CreateAccessToken) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(80)))
}

// Index sends the old access tokens page to Developers.
func (AccessTokens) Index(r *web.Request) *web.Response {
	return web.RedirectRoute("developers.show", "workspace", r.PathValue("workspace"))
}

func (AccessTokens) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CreateAccessToken]()
	if err != nil {
		return web.Fail(err)
	}

	abilities := []models.Ability{models.TemplatesRead}
	if form.CanEdit {
		if err := auth.Authorize(r, models.EditTemplates(&workspace)); err != nil {
			return web.Fail(err)
		}
		abilities = append(abilities, models.TemplatesWrite)
	}
	var restriction *models.Workspace
	if form.ThisWorkspaceOnly {
		restriction = &workspace
	}
	user := models.CurrentUser(r)
	token, plaintext, err := models.IssueAccessToken(r, user, form.Name, restriction, abilities)
	if err != nil {
		return web.Fail(err)
	}
	if err := auditToken(r, user, &token, "access_token.created"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "access_token", plaintext)

	return web.RedirectRoute("developers.show", "workspace", workspace.Slug)
}

func (AccessTokens) Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	token, err := model.Related[models.PersonalAccessToken](user, "personal_access_tokens").FromRoute(r, "access_token")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &token, db.Values{"revoked_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	if err := auditToken(r, user, &token, "access_token.revoked"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", token.Name+" was revoked.")

	return web.RedirectRoute("developers.show", "workspace", workspace.Slug)
}

func auditToken(r *web.Request, user *models.User, token *models.PersonalAccessToken, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: token.WorkspaceID,
		TargetType:  "personal_access_token",
		TargetID:    token.ID.String(),
		Summary:     map[string]any{"name": token.Name, "abilities": token.Abilities.V},
	}.Record(r)

	return err
}
