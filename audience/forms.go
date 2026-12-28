package audience

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/billing"
	"app/mailbox"
	"app/models"
)

// Answers is what somebody filled in on a sign-up form.
type Answers struct {
	Email string `json:"email" transform:"lowercase"`
	Name  string `json:"name"`
	// Fields are the form's extra questions, by key.
	Fields map[string]*string `json:"fields"`
}

const longestAnswer = 255

// FormOpen says whether the form takes sign-ups: it's on, and the workspace's plan has campaigns.
func FormOpen(ctx context.Context, form *models.SignupForm) (bool, error) {
	if !form.Enabled {
		return false, nil
	}
	gate, err := billing.GateOf(ctx, form.Workspace)

	return gate.Has(models.Marketing), err
}

// SignUp puts whoever filled in the form on its list, or says what's wrong with their address while they're there to fix it.
func SignUp(ctx context.Context, form *models.SignupForm, answers Answers) (models.MemberStatus, error) {
	checked, err := mailbox.CheckAddressNow(ctx, answers.Email)
	if err != nil {
		return "", err
	}
	switch checked.Problem {
	case mailbox.Mistyped:
		return "", actions.Invalid("email", "Did you mean "+checked.Suggestion+"?")
	case mailbox.ThrownAway:
		return "", actions.Invalid("email", "Use an address you'll keep.")
	case mailbox.NoMail:
		return "", actions.Invalid("email", "That address can't receive email. Check it for typos.")
	}
	settings := form.Settings.V
	member := NewMember{Email: answers.Email, Attributes: map[string]any{}}
	if settings.AskName {
		member.Name = shorten(answers.Name)
	}
	for _, field := range settings.Fields {
		if answer := answers.Fields[field.Key]; answer != nil && strings.TrimSpace(*answer) != "" {
			member.Attributes[field.Key] = shorten(*answer)
		}
	}
	if err := keepWhatWeKnow(ctx, form.WorkspaceID, &member); err != nil {
		return "", err
	}
	consent := Consent{Kind: models.ConsentForm, Detail: map[string]any{"source": "form", "form_id": form.ID, "text": settings.Consent}}
	contact, status, err := Subscribe(ctx, form.List, member, consent)
	if err != nil || !form.List.DoubleOptIn {
		return status, err
	}
	if status == models.MemberPending {
		err = recordConsent(ctx, &contact, &form.List.ID, consent)
	}

	// Whether an address was already subscribed is nobody else's business.
	return models.MemberPending, err
}

// keepWhatWeKnow drops answers a contact already has, since anybody can fill in a form with somebody else's address.
func keepWhatWeKnow(ctx context.Context, workspaceID uuid.UUID, member *NewMember) error {
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", workspaceID).WhereEq("email", member.Email).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if contact.Name != nil {
		member.Name = ""
	}
	for key := range contact.Attributes.V {
		delete(member.Attributes, key)
	}

	return nil
}

func shorten(answer string) string {
	runes := []rune(strings.TrimSpace(answer))

	return string(runes[:min(len(runes), longestAnswer)])
}

// ErrClosed is a form that no longer takes sign-ups.
var ErrClosed = errors.New("this form is closed")
