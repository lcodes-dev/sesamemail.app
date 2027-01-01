package conversations

import (
	"strings"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// Drafts keeps the team's unsaved reply on a conversation.
type Drafts struct{}

type Draft struct {
	Body string `json:"body"`
}

func (f *Draft) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Max(100_000)))
}

type draftResponse struct {
	Body       string    `json:"body"`
	AuthorName string    `json:"author_name"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Drafts) Update(r *web.Request) *web.Response {
	_, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Draft]()
	if err != nil {
		return web.Fail(err)
	}
	if strings.TrimSpace(form.Body) == "" {
		if err := models.DeleteConversationDraft(r, conversation.ID); err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]any{"draft": nil})
	}
	user := models.CurrentUser(r)
	draft, err := models.UpsertConversationDraft(r, conversation.ID, conversation.WorkspaceID, user.ID, "user", form.Body)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"draft": draftResponse{
		Body: draft.Body, AuthorName: user.Name, UpdatedAt: draft.UpdatedAt,
	}})
}

func (Drafts) Destroy(r *web.Request) *web.Response {
	_, conversation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := models.DeleteConversationDraft(r, conversation.ID); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"draft": nil})
	}

	return web.Back()
}
