package domains

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Index(r *web.Request) *web.Response {
	key := r.User[models.ApiKey]()

	identities, err := model.Query[models.Identity]().
		WhereEq("workspace_id", key.WorkspaceID).
		WhereEq("receiving", false).
		With("dns_records").
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	data := make([]map[string]any, len(identities))
	for i, identity := range identities {
		data[i] = map[string]any{
			"id":          identity.ID,
			"name":        identity.Name,
			"kind":        identity.Kind,
			"region":      identity.Region,
			"status":      identity.Status,
			"dns_records": identity.DnsRecords,
		}
	}

	return web.JSON(map[string]any{"data": data})
}
