package actions

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/models"
)

// ChosenPace is how fast campaigns should grow, for one campaign or for all of its sender's.
type ChosenPace struct {
	Name   models.PaceName `json:"name"`
	Custom *models.Pace    `json:"custom"`
	// ForSender changes the sender's pace, and with it every campaign that has none of its own.
	ForSender bool `json:"for_sender"`
}

func (p *ChosenPace) Rules() validation.Rules {
	return validation.For(p,
		rule.Field(&p.Name, rule.Required, rule.In(models.ConservativePace, models.ModeratePace, models.AggressivePace, models.CustomPace)),
	)
}

func validPace(pace models.Pace) bool {
	for provider, start := range pace.Starts {
		if start < 1 || !slices.Contains(models.Providers, provider) {
			return false
		}
	}

	return pace.Start >= 1 && pace.Growth >= 1 && pace.Growth <= 10 && pace.Every >= 1 && pace.Every <= 30 && pace.Max >= 0
}

// ChangeSenderPace sets how fast all of the sender's campaigns grow.
func ChangeSenderPace(ctx context.Context, sender *models.Identity, user *models.User, pace ChosenPace) error {
	if pace.Name == models.CustomPace && (pace.Custom == nil || !validPace(*pace.Custom)) {
		return Invalid("pace", "Start with at least 1 email a day, and grow at most 10 times at once.")
	}
	values := db.Values{"pace": pace.Name}
	if pace.Name == models.CustomPace {
		values["custom_pace"] = db.NewJSON(*pace.Custom)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, sender, values); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType: models.ActorUser, ActorID: &user.ID, Action: "sender.pace_changed", WorkspaceID: &sender.WorkspaceID,
			TargetType: "identity", TargetID: sender.ID.String(), Summary: map[string]any{"name": sender.Name, "pace": pace.Name},
		}.Record(ctx)

		return err
	})
}

// ChangeCampaignPace sets the pace of one campaign, or of its sender when that never had one, when asked to, and for
// custom paces, which only senders have.
func ChangeCampaignPace(ctx context.Context, campaign *models.Campaign, sender *models.Identity, user *models.User, pace ChosenPace) error {
	if !pace.ForSender && sender.Pace != nil && pace.Name != models.CustomPace {
		own := &pace.Name
		if *sender.Pace == pace.Name {
			own = nil
		}

		return model.Update(ctx, campaign, db.Values{"pace": own})
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := ChangeSenderPace(ctx, sender, user, pace); err != nil {
			return err
		}

		return model.Update(ctx, campaign, db.Values{"pace": nil})
	})
}
