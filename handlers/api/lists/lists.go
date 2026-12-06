package lists

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()

	lists, err := model.Query[models.ContactList]().
		WhereEq("workspace_id", key.WorkspaceID).
		OrderBy("name").
		WithCountQuery[models.Contact]("contacts", func(q *model.Builder[models.Contact]) *model.Builder[models.Contact] {
		return q.WhereEq("list_members.status", models.MemberSubscribed)
	}).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"data": lists})
}
