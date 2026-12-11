package inboxes

import (
	"cmp"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/handlers/conversations"
	"app/models"
)

// Batches changes the conversations picked in the list all at once.
type Batches struct{}

type Batch struct {
	conversations.Change
	IDs []uuid.UUID `json:"ids"`
}

func (f *Batch) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.IDs, rule.Required, rule.Max(500)).Label("conversations"),
		rule.Field(&f.Status, conversations.KnownStatus),
		rule.Field(&f.Priority, conversations.KnownPriority),
	)
}

func (Batches) Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.WorkConversations(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form Batch
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	picked, err := model.Related[models.Conversation](&workspace, "conversations").With("inbox").WhereIn("id", form.IDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, conversation := range picked {
		if refused, err := form.Refused(r, workspace.ID, conversation.Inbox); refused != nil || err != nil {
			return cmp.Or(refused, web.Fail(err))
		}
	}
	for _, conversation := range picked {
		if err := form.Apply(r, &workspace, &conversation); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}
