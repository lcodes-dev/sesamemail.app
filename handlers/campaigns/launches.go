package campaigns

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Launches struct{}

// GoAhead launches or resumes a campaign.
type GoAhead struct {
	// SendAnyway accepts links that don't work.
	SendAnyway bool `json:"send_anyway"`
}

func (f *GoAhead) Rules() validation.Rules { return validation.For(f) }

func (Launches) Store(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[GoAhead]()
	if err != nil {
		return web.Fail(err)
	}
	if campaign.Status != models.CampaignDraft {
		return web.Invalid("campaign", "This campaign has already been launched.")
	}
	if err := actions.LaunchDraft(r, &campaign, models.CurrentUser(r), form.SendAnyway); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", campaign.LaunchSummary())

	return web.RedirectRoute("campaigns.show", "workspace", &workspace, "campaign", &campaign)
}
