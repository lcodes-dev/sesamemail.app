package dashboard

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"uuid"

	"app/access"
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

// Show is the workspace's overview.
func Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	canManageBilling, err := auth.Can(r, models.ManageBilling(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	needs, err := NeedsOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection":             needs.Connection,
		"problems":               needs.Problems,
		"regions":                needs.Regions,
		"identities":             needs.Identities,
		"inboxes":                needs.Inboxes,
		"ai_drafts":              needs.AIDrafts,
		"first_run":              needs.FirstRun,
		"has_templates":          needs.HasTemplates,
		"has_keys":               needs.HasKeys,
		"billing":                needs.Billing,
		"paused":                 needs.Paused,
		"can_resume":             needs.CanResume,
		"permissions_outdated":   needs.PermissionsOutdated,
		"update_permissions_url": needs.UpdatePermissionsURL,
		// The page counts its own list, so the sidebar doesn't load it a second time.
		"needs": nil,
		"stats": inertia.Lazy(func(ctx context.Context) (models.Stats, error) {
			return models.StatsOf(ctx, &workspace.ID)
		}),
		"sending": inertia.Lazy(func(ctx context.Context) ([]models.CampaignUnderWay, error) {
			return models.CampaignsSendingNow(ctx, workspace.ID)
		}),
		"latest_events": inertia.Lazy(func(ctx context.Context) ([]models.LatestEvent, error) {
			return models.LatestEventsOf(ctx, workspace.ID, 4)
		}),
		"unanswered": inertia.Lazy(func(ctx context.Context) ([]unanswered, error) {
			return oldestUnanswered(ctx, &workspace)
		}),
		"can_manage_billing": canManageBilling,
	})
}

// oldestUnanswered are the three open conversations that have waited longest for a reply.
func oldestUnanswered(ctx context.Context, workspace *models.Workspace) ([]unanswered, error) {
	conversations, err := models.OldestUnanswered(workspace).With("inbox").Limit(3).Get(ctx)
	rows := make([]unanswered, len(conversations))
	for i, c := range conversations {
		rows[i] = unanswered{c.ID, c.InboxID, c.Inbox.Name, c.Inbox.Kind, c.Number, c.Subject, c.CustomerName, c.CustomerEmail, c.AssigneeID, c.LastMessageAt}
	}

	return rows, err
}

func wiringProblems(regions []models.ConnectionRegion) []string {
	problems := []string{}
	for _, region := range regions {
		if region.WiringStatus != models.WiringFailed {
			continue
		}
		problem := region.Region + ": "
		if region.WiringError != nil {
			problem += *region.WiringError
		}
		problems = append(problems, problem)
	}

	return problems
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
