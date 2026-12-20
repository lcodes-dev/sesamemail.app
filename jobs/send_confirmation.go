package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/actions"
	"app/mails"
	"app/models"
)

// SendConfirmation is the double opt-in email, sent through the workspace's own pipeline from the list's sender.
type SendConfirmation struct {
	ListID    uuid.UUID
	ContactID uuid.UUID
}

func (SendConfirmation) JobName() string { return "send_confirmation" }

func (SendConfirmation) JobOptions() queue.Options {
	return queue.Options{Queue: "default", Tries: 3, Backoff: []time.Duration{10 * time.Second, time.Minute}, Timeout: time.Minute}
}

func (j SendConfirmation) Handle(ctx context.Context) error {
	list, err := model.Find[models.ContactList](ctx, j.ListID)
	if db.IsNotFound(err) || list.FromAddress == nil {
		return nil
	} else if err != nil {
		return err
	}
	contact, err := model.Find[models.Contact](ctx, j.ContactID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if status, err := models.MemberStatusOf(ctx, &list, contact.ID); err != nil || status != models.MemberPending {
		return err
	}

	link, err := ConfirmationURL(ctx, &contact, &list)
	if err != nil {
		return err
	}
	email, err := mail.Render(ctx, mails.ConfirmSubscription{List: list.Name, URL: link})
	if err != nil {
		return err
	}
	workspace, err := model.Find[models.Workspace](ctx, list.WorkspaceID)
	if err != nil {
		return err
	}
	outgoing := actions.Outgoing{Payload: models.Payload{
		From:    *list.FromAddress,
		To:      []string{contact.Email},
		Subject: email.Subject,
		HTML:    models.OptionalString(email.HTML),
		Text:    models.OptionalString(email.Text),
	}}

	if _, _, err := actions.Admit(ctx, &workspace, actions.SystemSend, outgoing, ""); err != nil {
		if refused, ok := errors.AsType[*actions.SendError](err); ok {
			slog.WarnContext(ctx, "confirmation email refused", "list", list.ID, "contact", contact.ID, "refused", refused.Message)
			return nil
		}
		return err
	}

	return model.UpdateJoinRow(ctx, &list, contact.ID, db.Values{"confirm_sent_at": date.Now(ctx)}, "contacts")
}

// ConfirmationURL is the signed double opt-in confirmation link for a contact and list.
func ConfirmationURL(ctx context.Context, contact *models.Contact, list *models.ContactList) (string, error) {
	return urls.TemporarySignedRoute(ctx, "confirmations.show", 7*24*time.Hour, "contact", contact.ID.String(), "contact_list", list.ID.String())
}
