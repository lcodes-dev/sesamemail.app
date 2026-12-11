package dashboard

import (
	"cmp"
	"context"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
)

type regionCard struct {
	Region  string              `json:"region"`
	Status  models.WiringStatus `json:"status"`
	Access  models.RegionStatus `json:"access"`
	Max24h  float64             `json:"max_24h"`
	MaxRate float64             `json:"max_rate"`
	Sent24h float64             `json:"sent_24h"`
	Error   *string             `json:"error"`
}

func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	problems := []string{}
	if connection != nil {
		if problems, err = wiringProblems(r, connection); err != nil {
			return web.Fail(err)
		}
	}
	regions, err := workspace.Regions().OrderBy("region").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	identities, err := model.Related[models.Identity](&workspace, "identities").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := models.StatsOf(r, &workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	endpoints, err := models.HealthOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	failing := slices.DeleteFunc(endpoints, func(e models.EndpointHealth) bool { return !e.Failing() })
	sending, err := models.CampaignsSendingNow(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	latestEvents, err := models.LatestEventsOf(r, workspace.ID, 4)
	if err != nil {
		return web.Fail(err)
	}
	aiDrafts, err := models.AIDraftsOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	hasEvents, err := model.Related[models.EmailEvent](&workspace, "email_events").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	hasTemplates, err := model.Related[models.Template](&workspace, "templates").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	hasKeys, err := model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	summary, err := billing.SummaryOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	canResume, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	canManageBilling, err := auth.Can(r, models.ManageBilling(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	inboxes, err := models.InboxSummariesOf(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	var paused *string
	if workspace.SendingStatus == models.Paused {
		paused = cmp.Or(workspace.StatusNote, new(""))
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection":         connection,
		"regions":            cards(regions),
		"problems":           problems,
		"identities":         identities,
		"stats":              stats,
		"failing_webhooks":   failing,
		"sending":            sending,
		"latest_events":      latestEvents,
		"ai_drafts":          aiDrafts,
		"inboxes":            inboxes,
		"first_run":          !hasEvents,
		"has_templates":      hasTemplates,
		"has_keys":           hasKeys,
		"billing":            summary,
		"can_manage_billing": canManageBilling,
		"paused":             paused,
		"can_resume":         canResume,
	})
}

func wiringProblems(ctx context.Context, connection *models.AwsConnection) ([]string, error) {
	failed, err := connection.Regions().
		WhereEq("wiring_status", models.WiringFailed).
		OrderBy("region").
		Get(ctx)
	problems := make([]string, len(failed))
	for i, region := range failed {
		problems[i] = region.Region + ": "
		if region.WiringError != nil {
			problems[i] += *region.WiringError
		}
	}

	return problems, err
}

func cards(regions []models.ConnectionRegion) []regionCard {
	cards := make([]regionCard, len(regions))
	for i, region := range regions {
		cards[i] = regionCard{
			Region:  region.Region,
			Status:  region.WiringStatus,
			Access:  region.Status,
			Max24h:  region.Max24h,
			MaxRate: region.MaxRate,
			Sent24h: region.Sent24h,
			Error:   region.WiringError,
		}
	}

	return cards
}
