package dashboard

import (
	"context"
	"sync"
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

// Show is the workspace's overview. Each query is a lazy prop, so a partial reload runs only the ones it asks for.
func Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	canManageBilling, err := auth.Can(r, models.ManageBilling(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	needs := sync.OnceValues(func() (*Needs, error) { return NeedsOf(r, &workspace) })
	from := func(pick func(*Needs) any) *inertia.Prop {
		return inertia.Lazy(func(context.Context) (any, error) {
			loaded, err := needs()
			if err != nil {
				return nil, err
			}

			return pick(loaded), nil
		})
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection":             from(func(n *Needs) any { return n.Connection }),
		"problems":               from(func(n *Needs) any { return n.Problems }),
		"regions":                from(func(n *Needs) any { return n.Regions }),
		"identities":             from(func(n *Needs) any { return n.Identities }),
		"inboxes":                from(func(n *Needs) any { return n.Inboxes }),
		"ai_drafts":              from(func(n *Needs) any { return n.AIDrafts }),
		"first_run":              from(func(n *Needs) any { return n.FirstRun }),
		"has_templates":          from(func(n *Needs) any { return n.HasTemplates }),
		"has_keys":               from(func(n *Needs) any { return n.HasKeys }),
		"billing":                from(func(n *Needs) any { return n.Billing }),
		"paused":                 from(func(n *Needs) any { return n.Paused }),
		"can_resume":             from(func(n *Needs) any { return n.CanResume }),
		"permissions_outdated":   from(func(n *Needs) any { return n.PermissionsOutdated }),
		"update_permissions_url": from(func(n *Needs) any { return n.UpdatePermissionsURL }),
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
