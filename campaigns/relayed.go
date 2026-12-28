package campaigns

import (
	"context"

	"go.laravel.com/model"
	"uuid"

	"app/audience"
	"app/mailgun"
	"app/models"
)

func relayedEmails(ctx context.Context, campaign *models.Campaign) (map[uuid.UUID]models.RelayedContent, error) {
	emails, err := model.Query[models.RelayedEmail]().WhereEq("campaign_id", campaign.ID).Get(ctx)
	contents := make(map[uuid.UUID]models.RelayedContent, len(emails))
	for _, email := range emails {
		contents[email.ID] = email.Content.V
	}

	return contents, err
}

// prepareRelayed writes each person's copy of an email another app sends. The app keeps track of who wants it, so only
// people who can't or won't get email from this workspace at all are left out.
func prepareRelayed(ctx context.Context, f *feeding, recipients []models.CampaignRecipient) ([]preparedRecipient, error) {
	emails := make([]string, len(recipients))
	for i, recipient := range recipients {
		emails[i] = recipient.Email
	}
	suppressed, err := model.Related[models.Suppression](&f.workspace, "suppressions").WhereIn("email", emails).Pluck[string](ctx, "email")
	if err != nil {
		return nil, err
	}
	left, err := model.Query[models.RelayOptOut]().WhereEq("workspace_id", f.workspace.ID).WhereIn("email", emails).Pluck[string](ctx, "email")
	if err != nil {
		return nil, err
	}
	isSuppressed, hasLeft := setOf(suppressed), setOf(left)

	eligible := make([]preparedRecipient, 0, len(recipients))
	for i := range recipients {
		recipient := &recipients[i]
		reason := ""
		switch {
		case isSuppressed[recipient.Email]:
			reason = "suppressed"
		case hasLeft[recipient.Email]:
			reason = "unsubscribed"
		}
		if reason != "" {
			if err := finishRecipient(ctx, recipient, models.RecipientSkipped, reason); err != nil {
				return nil, err
			}
			continue
		}
		payload, err := composeRelayed(ctx, f, recipient)
		if err != nil {
			return nil, err
		}
		eligible = append(eligible, preparedRecipient{recipient: recipient, payload: payload})
	}

	return eligible, nil
}

func composeRelayed(ctx context.Context, f *feeding, recipient *models.CampaignRecipient) (models.Payload, error) {
	content := f.relayed[*recipient.RelayedEmailID]
	unsubscribe, err := audience.RelayedUnsubscribeURL(ctx, f.workspace.ID, content.Domain, recipient.Email, &recipient.ID)
	if err != nil {
		return models.Payload{}, err
	}
	person := mailgun.Person{Email: recipient.Email, Unsubscribe: unsubscribe}
	if recipient.Vars != nil {
		person.Vars = recipient.Vars.V
	}
	payload := content.Compose(person.Fill, person.Header)
	payload.To = []string{recipient.Email}
	payload.Tags = [][2]string{
		{"sesame_campaign", f.campaign.ID.String()},
		{"sesame_recipient", recipient.ID.String()},
		{"ses:feedback-id-a", models.FeedbackID(f.campaign.ID)},
	}
	if !payload.HasHeader("List-Unsubscribe") {
		// Gmail and Yahoo turn away bulk email that has no way out.
		payload.Headers = append(payload.Headers,
			[2]string{"List-Unsubscribe", "<" + unsubscribe + ">"},
			[2]string{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"})
	}

	return payload, nil
}
