// Package savedreplies keeps the answers a team sends often.
package savedreplies

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type SaveReply struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

func (f *SaveReply) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Body, rule.Required, rule.Max(20_000)),
	)
}

func Index(r *web.Request) *web.Response {
	workspace, err := workspaceFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	savedReplies, err := model.Related[models.SavedReply](&workspace, "saved_replies").OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("saved_replies/Index", inertia.Props{"saved_replies": savedReplies})
}

func Store(r *web.Request) *web.Response {
	workspace, err := workspaceFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	var form SaveReply
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	if err := model.Create(r, &models.SavedReply{WorkspaceID: workspace.ID, Name: form.Name, Body: form.Body}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Update(r *web.Request) *web.Response {
	workspace, err := workspaceFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := model.Related[models.SavedReply](&workspace, "saved_replies").FromRoute(r, "saved_reply")
	if err != nil {
		return web.Fail(err)
	}
	var form SaveReply
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &saved, db.Values{"name": form.Name, "body": form.Body}); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := workspaceFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := model.Related[models.SavedReply](&workspace, "saved_replies").FromRoute(r, "saved_reply")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &saved); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func workspaceFromRoute(r *web.Request) (models.Workspace, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, err
	}

	return workspace, auth.Authorize(r, models.WorkConversations(&workspace))
}
