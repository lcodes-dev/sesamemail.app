package messages

import (
	"net/http"
	"net/url"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Filters struct {
	State models.MessageState `json:"state"`
}

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.ReadScope); err != nil {
		return web.Fail(err)
	}
	filters, err := r.Query[Filters]()
	if err != nil {
		return web.Fail(err)
	}

	messages, err := model.Query[models.Message]().
		WhereEq("workspace_id", key.WorkspaceID).
		When(filters.State != "", func(q *model.Builder[models.Message]) *model.Builder[models.Message] {
			return q.WhereEq("state", filters.State)
		}).
		Latest("created_at").
		Latest("id").
		CursorPaginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(messages.Appends(url.Values{"state": {string(filters.State)}}))
}

func Show(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()
	if err := actions.Require(key, models.ReadScope); err != nil {
		return web.Fail(err)
	}
	message, err := model.FromRoute[models.Message](r, "message")
	if err != nil {
		return web.Fail(err)
	}
	if message.WorkspaceID != key.WorkspaceID {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(message)
}
