package relays

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/models"
)

type Suppressions struct{}

// reasonsOf are why Sesame stopped emailing the addresses on each of Mailgun's lists. An address somebody added by hand
// or imported counts as unsubscribed.
var reasonsOf = map[string]models.SuppressionReason{
	"bounces": models.Bounced, "complaints": models.Complained, "unsubscribes": models.Manual,
}

// Destroy lets an address get email again. Apps ask for all three lists in turn, so one that isn't there is fine.
func (Suppressions) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	list, address := r.PathValue("list"), strings.ToLower(r.PathValue("email"))
	reason, ok := reasonsOf[list]
	if !ok {
		return web.Fail(&actions.SendError{Status: http.StatusNotFound, Message: "Sesame can take an address off bounces, complaints and unsubscribes only."})
	}
	suppression, err := model.Related[models.Suppression](&workspace, "suppressions").WhereEq("email", address).WhereEq("reason", reason).First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err == nil {
		if err := actions.UnsuppressAddress(r, &workspace, &suppression); err != nil {
			return web.Fail(err)
		}
	}
	if reason == models.Manual {
		if _, err := model.Query[models.RelayOptOut]().WhereEq("workspace_id", workspace.ID).WhereEq("email", address).Delete(r); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(map[string]string{"address": address, "message": "The address can get email again."})
}
