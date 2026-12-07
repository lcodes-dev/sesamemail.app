package webhooks

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

// EventTypes are the events an endpoint can subscribe to: every SES event type, plus Sesame's own send outcomes.
var EventTypes = []string{
	"message.accepted",
	"message.rejected",
	"send",
	"delivery",
	"bounce",
	"complaint",
	"reject",
	"delivery_delay",
	"open",
	"click",
	"rendering_failure",
	"subscription",
}

type SaveEndpoint struct {
	URL        string   `json:"url"`
	EventTypes []string `json:"event_types"`
	Enabled    *bool    `json:"enabled"`
}

func (f *SaveEndpoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.URL, rule.Max(2048)),
		rule.Field(&f.EventTypes, rule.Required, rule.Distinct),
	)
}

type successRate struct {
	EndpointID uuid.UUID `json:"endpoint_id"`
	Delivered  int64     `json:"delivered"`
	Total      int64     `json:"total"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	endpoints, err := models.HealthOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	deliveries, err := model.Query[models.WebhookDelivery]().WhereEq("workspace_id", workspace.ID).Latest("created_at").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rates, err := db.Select[successRate](r, `
		select endpoint_id, count(*) filter (where status = ?) as delivered, count(*) as total
		from webhook_deliveries where workspace_id = ? and created_at >= ?
		group by endpoint_id`,
		models.DeliveryDelivered, workspace.ID, date.Now(r).Add(-7*24*time.Hour))
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	secret, err := model.Find[models.WebhookSecret](r, workspace.ID)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	var shown *string
	if err == nil && canManage {
		shown = &secret.Secret.Value
	}

	return inertia.Render("webhooks/Index", inertia.Props{
		"endpoints":     endpoints,
		"deliveries":    deliveries,
		"success_rates": rates,
		"secret":        shown,
		"rotated_at":    secret.RotatedAt,
		"event_types":   EventTypes,
		"can_manage":    canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, form, err := validated(r)
	if err != nil {
		return web.Fail(err)
	}

	endpoint := models.Webhook{
		WorkspaceID: workspace.ID,
		URL:         form.URL,
		EventTypes:  db.JSON[[]string]{V: form.EventTypes},
		Enabled:     *cmp.Or(form.Enabled, new(true)),
	}
	if err := model.Create(r, &endpoint); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Endpoint added.")

	return RedirectToIndex(&workspace)
}

func Update(r *web.Request) *web.Response {
	workspace, form, err := validated(r)
	if err != nil {
		return web.Fail(err)
	}
	endpoint, err := model.Related[models.Webhook](&workspace, "webhooks").FromRoute(r, "webhook")
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &endpoint, db.Values{
		"url":         form.URL,
		"event_types": db.JSON[[]string]{V: form.EventTypes},
		"enabled":     cmp.Or(form.Enabled, &endpoint.Enabled),
	})
	if err != nil {
		return web.Fail(err)
	}

	return RedirectToIndex(&workspace)
}

func Destroy(r *web.Request) *web.Response {
	workspace, endpoint, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &endpoint); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Endpoint deleted.")

	return RedirectToIndex(&workspace)
}

// Find is the workspace and its endpoint that the route names, once the user may manage sending.
func Find(r *web.Request) (models.Workspace, models.Webhook, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Webhook{}, err
	}
	endpoint, err := model.Related[models.Webhook](&workspace, "webhooks").FromRoute(r, "webhook")
	if err != nil {
		return workspace, endpoint, err
	}

	return workspace, endpoint, auth.Authorize(r, models.ManageSending(&workspace))
}

func RedirectToIndex(workspace *models.Workspace) *web.Response {
	return web.RedirectRoute("webhooks.index", "workspace", workspace.Slug)
}

// validated authorizes the user and checks what rules can't: known event types, and https unless private targets
// are allowed, where plain http is for trying webhooks against a local server.
func validated(r *web.Request) (models.Workspace, SaveEndpoint, error) {
	var form SaveEndpoint
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, form, err
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return workspace, form, err
	}
	if err := r.ValidateInto(&form); err != nil {
		return workspace, form, err
	}

	for _, eventType := range form.EventTypes {
		if !slices.Contains(EventTypes, eventType) {
			return workspace, form, actions.Invalid("event_types", eventType+" isn't an event type.")
		}
	}
	allowPrivate, err := models.Policy[bool](r, "webhooks.allow_private_targets")
	if err != nil {
		return workspace, form, err
	}
	local := strings.HasPrefix(form.URL, "http://localhost") || strings.HasPrefix(form.URL, "http://127.0.0.1")
	if !strings.HasPrefix(form.URL, "https://") && !(allowPrivate && local) {
		return workspace, form, actions.Invalid("url", "Use an https:// address.")
	}

	return workspace, form, nil
}
