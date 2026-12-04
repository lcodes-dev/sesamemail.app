package limitrequests

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Index lists the requests waiting for a decision first, then the latest decided ones.
func Index(r *web.Request) *web.Response {
	pending, err := model.Query[models.LimitRequest]().
		WhereEq("status", models.RequestPending).
		With("workspace").
		OrderBy("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	decided, err := model.Query[models.LimitRequest]().
		WhereNe("status", models.RequestPending).
		With("workspace").
		OrderByDesc("decided_at").
		Limit(20).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	maxWithoutReview, err := models.Policy[int32](r, "tenant.max_quota_without_review")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/LimitRequests", inertia.Props{
		"pending":            rows(pending),
		"decided":            rows(decided),
		"max_without_review": maxWithoutReview,
	})
}

func rows(requests []models.LimitRequest) []map[string]any {
	rows := make([]map[string]any, len(requests))
	for i, request := range requests {
		rows[i] = map[string]any{
			"id":              request.ID,
			"reference":       request.Reference(),
			"workspace":       request.Workspace.Name,
			"region":          request.Region,
			"kind":            request.Kind,
			"current_quota":   request.CurrentQuota,
			"requested_quota": request.RequestedQuota,
			"use_case":        request.UseCase,
			"status":          request.Status,
			"decision_note":   request.DecisionNote,
			"created_at":      request.CreatedAt,
			"decided_at":      request.DecidedAt,
		}
	}

	return rows
}
