package campaigns

import (
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/campaigns"
	"app/models"
)

// Placements send the campaign to the team's own mailboxes, to see which folder it lands in.
type Placements struct{}

type TryMailboxes struct {
	Emails []string `json:"emails" transform:"lowercase"`
}

func (f *TryMailboxes) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Emails, rule.Required, rule.Max(10), rule.Each(rule.Email, rule.Max(254))),
	)
}

type SayWhere struct {
	Landed models.Landing `json:"landed"`
}

func (f *SayWhere) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Landed, rule.Required, rule.In(models.LandedInbox, models.LandedPromotions, models.LandedSpam, models.LandedNowhere)),
	)
}

func (Placements) Store(r *web.Request) *web.Response {
	workspace, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[TryMailboxes]()
	if err != nil {
		return web.Fail(err)
	}
	slices.Sort(form.Emails)
	if err := campaigns.TestPlacement(r, &workspace, &campaign, slices.Compact(form.Emails)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sent. Look for it in each mailbox, and say where it is.")

	return web.Back()
}

func (Placements) Update(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	test, err := model.Related[models.PlacementTest](&campaign, "placement_tests").FromRoute(r, "placement")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SayWhere]()
	if err != nil {
		return web.Fail(err)
	}
	if err := campaigns.NoteLanding(r, &campaign, &test, form.Landed); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
