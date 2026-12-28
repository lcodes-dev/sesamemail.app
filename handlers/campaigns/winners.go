package campaigns

import (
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

// Winners ends a subject test early, with the version a person picked.
type Winners struct{}

type PickVersion struct {
	VariantID uuid.UUID `json:"variant_id"`
}

func (f *PickVersion) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.VariantID, rule.Required))
}

func (Winners) Store(r *web.Request) *web.Response {
	_, campaign, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PickVersion]()
	if err != nil {
		return web.Fail(err)
	}
	variant, err := model.Related[models.CampaignVariant](&campaign, "variants").WhereEq("id", form.VariantID).First(r)
	if db.IsNotFound(err) {
		return web.Invalid("campaign", "Pick one of this campaign's subject lines.")
	} else if err != nil {
		return web.Fail(err)
	}
	sent, err := actions.SendWinner(r, &campaign, variant.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !sent {
		return web.Invalid("campaign", "The test is already over.")
	}
	inertia.Flash(r, "toast", "Sending “"+variant.Subject+"” to everyone else.")

	return web.Back()
}
