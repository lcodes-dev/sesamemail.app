package campaigns

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/dns"
	"app/mailbox"
	"app/models"
)

// TestPlacement sends the campaign's email to mailboxes of the team's own, for them to say where it landed. It counts
// nowhere: a test says nothing about the campaign's readers.
func TestPlacement(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, emails []string) error {
	if campaign.Relayed() {
		return actions.Invalid("emails", "Send the test from the app this campaign comes from.")
	}
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return err
	}
	vars, err := actions.SampleVars(ctx, workspace)
	if err != nil {
		return err
	}
	rendered, err := actions.RenderVersion(&version, vars)
	if err != nil {
		return actions.Invalid("emails", err.Error())
	}
	if campaign.SubjectOverride != nil {
		rendered.Subject = *campaign.SubjectOverride
	}
	for _, email := range emails {
		outgoing := actions.Outgoing{
			Payload: models.Payload{From: campaign.FromAddress, To: []string{email}, Subject: rendered.Subject, HTML: &rendered.HTML, Text: rendered.Text},
			Region:  campaign.Region,
		}
		if _, _, err := actions.Admit(ctx, workspace, actions.TestSend, outgoing, ""); err != nil {
			if refused, ok := errors.AsType[*actions.SendError](err); ok {
				return actions.Invalid("emails", email+": "+refused.Message)
			}
			return err
		}
		provider, err := mailbox.Of(ctx, dns.DomainOf(email))
		if err != nil {
			return err
		}
		now := date.Now(ctx)
		_, err = db.Table("placement_tests").UpsertSet(ctx,
			[]db.Values{{
				"id": uuid.NewV7(), "campaign_id": campaign.ID, "email": email, "provider": provider, "created_at": now, "updated_at": now,
			}},
			[]string{"campaign_id", "email"},
			db.Values{"landed": nil, "updated_at": now},
		)
		if err != nil {
			return err
		}
	}

	return nil
}

// NoteLanding keeps where a test email landed. One in the spam folder is proof enough to say so on Deliverability.
func NoteLanding(ctx context.Context, campaign *models.Campaign, test *models.PlacementTest, landed models.Landing) error {
	if err := model.Update(ctx, test, db.Values{"landed": landed}); err != nil || landed != models.LandedSpam || campaign.IdentityID == nil {
		return err
	}
	sender, err := model.Find[models.Identity](ctx, *campaign.IdentityID)
	if err != nil {
		return err
	}
	standing, err := models.StandingWith(ctx, sender.ID, test.Provider)
	if err != nil || standing.Stage != nil || standing.Health == models.Blocked {
		return err
	}

	return changeHealth(ctx, &sender, &standing, models.LikelySpam, "A test of “"+campaign.Name+"” landed in the spam folder.", nil)
}
