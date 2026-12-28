package audience

import (
	"context"
	"maps"

	"app/actions"
	"app/models"
)

// Write is one contact's copy of an email. Marketing goes to a list, and carries the ways to leave it; an email without
// a list is about their account and has none. More are values besides what's known about the contact.
func Write(ctx context.Context, email *actions.CompiledTemplate, contact *models.Contact, list *models.ContactList, more map[string]any) (models.Payload, error) {
	unsubscribe, preferences := "", ""
	if list != nil {
		var err error
		if unsubscribe, err = UnsubscribeURL(ctx, contact, list); err != nil {
			return models.Payload{}, err
		}
		if preferences, err = PreferencesURL(ctx, contact); err != nil {
			return models.Payload{}, err
		}
	}
	vars := actions.ContactVars(contact.Email, contact.Name, contact.Attributes.V, unsubscribe, preferences)
	maps.Copy(vars, more)
	rendered, err := email.Render(vars)
	if err != nil {
		return models.Payload{}, err
	}
	payload := models.Payload{Subject: rendered.Subject, HTML: &rendered.HTML, Text: rendered.Text, Marketing: list != nil}
	if list != nil {
		payload.Headers = [][2]string{
			{"List-Unsubscribe", "<" + unsubscribe + ">"},
			{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
		}
	}

	return payload, nil
}
