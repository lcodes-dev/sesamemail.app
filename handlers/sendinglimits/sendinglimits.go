package sendinglimits

import (
	"cmp"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Show lists a tenant's quota per region, what it used in the last day, and its requests for more.
func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if workspace.Mode != models.Tenant {
		return web.Abort(http.StatusNotFound)
	}

	workspaceRegions, err := model.Related[models.WorkspaceRegion](&workspace, "regions").With("connection_region").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions := make([]map[string]any, len(workspaceRegions))
	for i, region := range workspaceRegions {
		sent, err := region.Sent24h(r)
		if err != nil {
			return web.Fail(err)
		}
		regions[i] = map[string]any{
			"region":      region.Region,
			"status":      region.Status,
			"daily_quota": region.DailyQuota,
			"sent_24h":    sent,
			"max_rate":    cmp.Or(region.MaxRate, &region.ConnectionRegion.MaxRate),
		}
	}
	limitRequests, err := model.Related[models.LimitRequest](&workspace, "limit_requests").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	requests := make([]map[string]any, len(limitRequests))
	for i, request := range limitRequests {
		requests[i] = map[string]any{
			"id":              request.ID,
			"reference":       request.Reference(),
			"region":          request.Region,
			"kind":            request.Kind,
			"current_quota":   request.CurrentQuota,
			"requested_quota": request.RequestedQuota,
			"status":          request.Status,
			"decision_note":   request.DecisionNote,
			"created_at":      request.CreatedAt,
			"decided_at":      request.DecidedAt,
		}
	}
	maxWithoutReview, err := models.Policy[int32](r, "tenant.max_quota_without_review")
	if err != nil {
		return web.Fail(err)
	}
	canRequest, err := auth.Can(r, models.CreateLimitRequest(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("sending_limits/Show", inertia.Props{
		"sending_status":     workspace.SendingStatus,
		"status_note":        workspace.StatusNote,
		"regions":            regions,
		"requests":           requests,
		"max_without_review": maxWithoutReview,
		"can_request":        canRequest,
	})
}
