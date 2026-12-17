package inboxes

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
)

// Batches changes the conversations picked in the list all at once.
type Batches struct{}

type Batch struct {
	actions.ConversationChange
	IDs []uuid.UUID `json:"ids"`
}

func (f *Batch) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Max(500)).Label("conversations"),
		rule.Field(&f.Status, models.KnownStatus),
		rule.Field(&f.Priority, models.KnownPriority),
	)
}

func (Batches) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Batch]()
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.ApplyConversationBatch(r, &workspace, form.IDs, form.ConversationChange); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
