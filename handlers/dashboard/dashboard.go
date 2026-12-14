package dashboard

import (
	"cmp"
	"context"
	"sync"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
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
	workspace := access.Workspace(r)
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

	var (
		regionsOnce   sync.Once
		loadedRegions []models.ConnectionRegion
		regionsErr    error
	)
	regions := func(ctx context.Context) ([]models.ConnectionRegion, error) {
		regionsOnce.Do(func() {
			if connection == nil {
				return
			}
			loadedRegions, regionsErr = connection.SortedRegions(ctx)
		})

		return loadedRegions, regionsErr
	}

	return inertia.Render("Dashboard", inertia.Props{
		"connection": connection,
		"problems": inertia.Lazy(func(ctx context.Context) ([]string, error) {
			loaded, err := regions(ctx)
			return wiringProblems(loaded), err
		}),
		"regions": inertia.Lazy(func(ctx context.Context) ([]regionCard, error) {
			loaded, err := regions(ctx)
			return cards(loaded), err
		}),
		"identities": inertia.Lazy(model.Related[models.Identity](&workspace, "identities").OrderBy("created_at").Get),
		"stats": inertia.Lazy(func(ctx context.Context) (models.Stats, error) {
			return models.StatsOf(ctx, &workspace.ID)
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
