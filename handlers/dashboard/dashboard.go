package dashboard

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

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

// unanswered is a conversation whose customer is still waiting for a first word back, for the overview to act on.
type unanswered struct {
	ID            uuid.UUID        `json:"id"`
	InboxID       uuid.UUID        `json:"inbox_id"`
	Inbox         string           `json:"inbox"`
	Kind          models.InboxKind `json:"kind"`
	Number        int32            `json:"number"`
	Subject       string           `json:"subject"`
	CustomerName  *string          `json:"customer_name"`
	CustomerEmail string           `json:"customer_email"`
	AssigneeID    *uuid.UUID       `json:"assignee_id"`
	LastMessageAt time.Time        `json:"last_message_at"`
}

// Show is the workspace's overview. Each query is a lazy prop, so a partial reload runs only the ones it asks for.
func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	connection, err := models.ConnectionOf(r, &workspace)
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
	works, err := auth.Can(r, models.WorkConversations(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var paused *string
	if workspace.SendingStatus == models.Paused {
		paused = cmp.Or(workspace.StatusNote, new(""))
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection": connection,
		"problems":   inertia.Lazy(func(ctx context.Context) ([]string, error) { return wiringProblems(ctx, connection) }),
		"regions": inertia.Lazy(func(ctx context.Context) ([]regionCard, error) {
			regions, err := workspace.Regions().OrderBy("region").Get(ctx)
			return cards(regions), err
		}),
		"identities": inertia.Lazy(model.Related[models.Identity](&workspace, "identities").OrderBy("created_at").Get),
		"stats": inertia.Lazy(func(ctx context.Context) (models.Stats, error) {
			return models.StatsOf(ctx, &workspace.ID)
		}),
		"failing_webhooks": inertia.Lazy(func(ctx context.Context) ([]models.EndpointHealth, error) {
			endpoints, err := models.HealthOf(ctx, workspace.ID)
			return slices.DeleteFunc(endpoints, func(e models.EndpointHealth) bool { return !e.Failing() }), err
		}),
		"sending": inertia.Lazy(func(ctx context.Context) ([]models.CampaignUnderWay, error) {
			return models.CampaignsSendingNow(ctx, workspace.ID)
		}),
		"latest_events": inertia.Lazy(func(ctx context.Context) ([]models.LatestEvent, error) {
			return models.LatestEventsOf(ctx, workspace.ID, 4)
		}),
		"ai_drafts": inertia.Lazy(func(ctx context.Context) ([]models.AIDraft, error) {
			return models.AIDraftsOf(ctx, workspace.ID)
		}),
		"unanswered": inertia.Lazy(func(ctx context.Context) ([]unanswered, error) {
			if !works {
				return []unanswered{}, nil
			}
			return oldestUnanswered(ctx, &workspace)
		}),
		"inboxes": inertia.Lazy(func(ctx context.Context) ([]models.InboxSummary, error) {
			return models.InboxSummariesOf(ctx, workspace.ID)
		}),
		"first_run": inertia.Lazy(func(ctx context.Context) (bool, error) {
			hasEvents, err := model.Related[models.EmailEvent](&workspace, "email_events").Exists(ctx)
			return !hasEvents, err
		}),
		"has_templates":      inertia.Lazy(model.Related[models.Template](&workspace, "templates").Exists),
		"has_keys":           inertia.Lazy(model.Related[models.ApiKey](&workspace, "api_keys").WhereNull("revoked_at").Exists),
		"billing":            inertia.Lazy(func(ctx context.Context) (*billing.Summary, error) { return billing.SummaryOf(ctx, &workspace) }),
		"can_manage_billing": canManageBilling,
		"paused":             paused,
		"can_resume":         canResume,
	})
}

// oldestUnanswered are the three open conversations that have waited longest for a reply.
func oldestUnanswered(ctx context.Context, workspace *models.Workspace) ([]unanswered, error) {
	conversations, err := model.Related[models.Conversation](workspace, "conversations").
		With("inbox").
		WhereEq("status", models.ConversationOpen).
		WhereEq("last_from_us", false).
		OrderBy("last_message_at").
		Limit(3).
		Get(ctx)
	rows := make([]unanswered, len(conversations))
	for i, c := range conversations {
		rows[i] = unanswered{c.ID, c.InboxID, c.Inbox.Name, c.Inbox.Kind, c.Number, c.Subject, c.CustomerName, c.CustomerEmail, c.AssigneeID, c.LastMessageAt}
	}

	return rows, err
}

func wiringProblems(ctx context.Context, connection *models.AwsConnection) ([]string, error) {
	if connection == nil {
		return []string{}, nil
	}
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
