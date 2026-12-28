// Package audience keeps contacts on lists with their consent: subscribing, confirming and leaving.
package audience

import (
	"context"
	"maps"
	"reflect"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/dns"
	"app/events"
	"app/jobs"
	"app/mailbox"
	"app/models"
)

type NewMember struct {
	Email      string
	Name       string
	Attributes map[string]any
}

// Consent is how someone came to be on a list. Attested means the workspace vouches they already agreed.
type Consent struct {
	Kind     models.ConsentKind
	Attested bool
	Detail   map[string]any
}

// Subscribe adds the contact to the list, or leaves them where they are if already subscribed. A double opt-in list
// holds them as pending until they confirm, unless the workspace attests they already agreed.
func Subscribe(ctx context.Context, list *models.ContactList, member NewMember, consent Consent) (models.Contact, models.MemberStatus, error) {
	contact, _, err := Upsert(ctx, list.WorkspaceID, member)
	if err != nil {
		return contact, "", err
	}
	status, err := Join(ctx, list, &contact, consent)

	return contact, status, err
}

// Join puts an existing contact on the list, with the same rules as Subscribe.
func Join(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) (models.MemberStatus, error) {
	current, err := models.MemberStatusOf(ctx, list, contact.ID)
	if err != nil {
		return "", err
	}

	confirming := list.DoubleOptIn && !consent.Attested
	switch {
	case current == models.MemberSubscribed:
		return current, nil
	case current == models.MemberPending && confirming:
		return current, nil
	case confirming:
		if err := setStatus(ctx, list, contact.ID, current != "", models.MemberPending); err != nil {
			return "", err
		}
		_, err := queue.Dispatch(ctx, jobs.SendConfirmation{ListID: list.ID, ContactID: contact.ID})

		return models.MemberPending, err
	}

	if err := setStatus(ctx, list, contact.ID, current != "", models.MemberSubscribed); err != nil {
		return "", err
	}
	if err := recordConsent(ctx, contact, &list.ID, consent); err != nil {
		return "", err
	}

	return models.MemberSubscribed, announce(ctx, events.ContactSubscribed, list, contact, consent)
}

// Confirm subscribes a pending member. Anyone already subscribed or unsubscribed stays as they are.
func Confirm(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) (bool, error) {
	status, err := models.MemberStatusOf(ctx, list, contact.ID)
	if err != nil || status != models.MemberPending {
		return false, err
	}

	if err := setStatus(ctx, list, contact.ID, true, models.MemberSubscribed); err != nil {
		return false, err
	}

	if err := recordConsent(ctx, contact, &list.ID, consent); err != nil {
		return false, err
	}

	return true, announce(ctx, events.ContactConfirmed, list, contact, consent)
}

// Resubscribe puts a contact who left back on the list, at their own request from the preference page.
func Resubscribe(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) error {
	if err := setStatus(ctx, list, contact.ID, true, models.MemberSubscribed); err != nil {
		return err
	}

	if err := recordConsent(ctx, contact, &list.ID, consent); err != nil {
		return err
	}

	return announce(ctx, events.ContactSubscribed, list, contact, consent)
}

// Unsubscribe takes the contact off the list for good, keeping the row so nothing re-adds them by accident. Repeats
// are no-ops.
func Unsubscribe(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) error {
	status, err := models.MemberStatusOf(ctx, list, contact.ID)
	if err != nil || status == "" || status == models.MemberUnsubscribed {
		return err
	}

	err = model.UpdateJoinRow(ctx, list, contact.ID, db.Values{
		"status":          models.MemberUnsubscribed,
		"unsubscribed_at": date.Now(ctx),
	}, "contacts")
	if err != nil {
		return err
	}

	if err := recordConsent(ctx, contact, &list.ID, consent); err != nil {
		return err
	}

	return announce(ctx, events.ContactUnsubscribed, list, contact, consent)
}

func announce(ctx context.Context, kind events.Type, list *models.ContactList, contact *models.Contact, consent Consent) error {
	return event.Dispatch(ctx, events.Activity{
		WorkspaceID: list.WorkspaceID,
		Type:        kind,
		OccurredAt:  date.Now(ctx),
		ContactID:   &contact.ID,
		Data: map[string]any{
			"contact_id": contact.ID, "email": contact.Email, "name": contact.Name, "list_id": list.ID, "list": list.Name,
			"how": consent.Kind,
		},
	})
}

// UnsubscribeURL takes a contact off one list. It never expires: old emails must keep working.
func UnsubscribeURL(ctx context.Context, contact *models.Contact, list *models.ContactList) (string, error) {
	return urls.SignedRoute(ctx, "unsubscribes.show", "contact", contact.ID.String(), "contact_list", list.ID.String())
}

// RelayedUnsubscribeURL is where somebody stops the bulk email other apps send through the workspace, for apps that have
// no page of their own.
func RelayedUnsubscribeURL(ctx context.Context, workspaceID uuid.UUID, domain, email string, recipientID *uuid.UUID) (string, error) {
	params := []any{"workspace", workspaceID.String(), "domain", domain, "email", email}
	if recipientID != nil {
		params = append(params, "recipient", recipientID.String())
	}

	return urls.SignedRoute(ctx, "relayed-unsubscribes.show", params...)
}

func PreferencesURL(ctx context.Context, contact *models.Contact) (string, error) {
	return urls.SignedRoute(ctx, "preferences.show", "contact", contact.ID.String())
}

func recordConsent(ctx context.Context, contact *models.Contact, listID *uuid.UUID, consent Consent) error {
	record := models.ConsentRecord{
		WorkspaceID: contact.WorkspaceID,
		ContactID:   contact.ID,
		ListID:      listID,
		Kind:        consent.Kind,
	}
	if consent.Detail != nil {
		record.Detail = &db.JSON[map[string]any]{V: consent.Detail}
	}

	return model.Create(ctx, &record)
}

// Upsert finds the workspace's contact by email, or creates it, and merges in the name and attributes. An attribute
// set to nil is removed.
func Upsert(ctx context.Context, workspaceID uuid.UUID, member NewMember) (models.Contact, bool, error) {
	email := strings.ToLower(strings.TrimSpace(member.Email))
	contact, created, err := model.FirstOrCreate[models.Contact](ctx,
		db.Values{"workspace_id": workspaceID, "email": email},
		db.Values{},
	)
	if err != nil {
		return contact, created, err
	}
	if created {
		if err := mailbox.Learn(ctx, dns.DomainOf(email)); err != nil {
			return contact, created, err
		}
	}

	attributes := maps.Clone(contact.Attributes.V)
	if attributes == nil {
		attributes = map[string]any{}
	}
	for key, value := range member.Attributes {
		if value == nil {
			delete(attributes, key)
		} else {
			attributes[key] = value
		}
	}
	name := contact.Name
	if strings.TrimSpace(member.Name) != "" {
		name = &member.Name
	}
	if (len(member.Attributes) > 0 && !reflect.DeepEqual(attributes, contact.Attributes.V)) || !models.EqualString(name, contact.Name) {
		err = model.Update(ctx, &contact, db.Values{"name": name, "attributes": db.JSON[map[string]any]{V: attributes}})
	}

	return contact, created, err
}

func setStatus(ctx context.Context, list *models.ContactList, contactID uuid.UUID, exists bool, status models.MemberStatus) error {
	values := db.Values{"status": status, "subscribed_at": nil, "unsubscribed_at": nil}
	if status == models.MemberSubscribed {
		values["subscribed_at"] = date.Now(ctx)
	}

	if exists {
		return model.UpdateJoinRow(ctx, list, contactID, values, "contacts")
	}

	return model.AttachWith(ctx, list, map[uuid.UUID]db.Values{contactID: values}, "contacts")
}
