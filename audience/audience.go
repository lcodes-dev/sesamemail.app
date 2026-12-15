// Package audience keeps contacts on lists with their consent: subscribing, confirming and leaving.
package audience

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"go.laravel.com/web"
	"uuid"

	"app/models"
)

type NewMember struct {
	Email      string
	Name       string
	Attributes map[string]any
}

// Consent is how someone came to be on a list. Attested means the workspace vouches they already agreed.
type Consent struct {
	Kind      models.ConsentKind
	Attested  bool
	IP        *string
	UserAgent *string
	Detail    map[string]any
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
	current, err := MemberStatusOf(ctx, list, contact.ID)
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
		_, err := queue.Dispatch(ctx, SendConfirmation{ListID: list.ID, ContactID: contact.ID})

		return models.MemberPending, err
	}

	if err := setStatus(ctx, list, contact.ID, current != "", models.MemberSubscribed); err != nil {
		return "", err
	}

	return models.MemberSubscribed, RecordConsent(ctx, contact, &list.ID, consent)
}

// Confirm subscribes a pending member. Anyone already subscribed or unsubscribed stays as they are.
func Confirm(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) (bool, error) {
	status, err := MemberStatusOf(ctx, list, contact.ID)
	if err != nil || status != models.MemberPending {
		return false, err
	}

	if err := setStatus(ctx, list, contact.ID, true, models.MemberSubscribed); err != nil {
		return false, err
	}

	return true, RecordConsent(ctx, contact, &list.ID, consent)
}

// Resubscribe puts a contact who left back on the list, at their own request from the preference page.
func Resubscribe(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) error {
	if err := setStatus(ctx, list, contact.ID, true, models.MemberSubscribed); err != nil {
		return err
	}

	return RecordConsent(ctx, contact, &list.ID, consent)
}

// Unsubscribe takes the contact off the list for good, keeping the row so nothing re-adds them by accident. Repeats
// are no-ops.
func Unsubscribe(ctx context.Context, list *models.ContactList, contact *models.Contact, consent Consent) error {
	status, err := MemberStatusOf(ctx, list, contact.ID)
	if err != nil || status == "" || status == models.MemberUnsubscribed {
		return err
	}

	err = model.UpdateJoinRow(ctx, list, "contacts", contact.ID, db.Values{
		"status":          models.MemberUnsubscribed,
		"unsubscribed_at": date.Now(ctx),
	})
	if err != nil {
		return err
	}

	return RecordConsent(ctx, contact, &list.ID, consent)
}

// UnsubscribeURL takes a contact off one list. It never expires: old emails must keep working.
func UnsubscribeURL(ctx context.Context, contact *models.Contact, list *models.ContactList) (string, error) {
	return urls.SignedRoute(ctx, "unsubscribes.show", "contact", contact.ID.String(), "contact_list", list.ID.String())
}

func PreferencesURL(ctx context.Context, contact *models.Contact) (string, error) {
	return urls.SignedRoute(ctx, "preferences.show", "contact", contact.ID.String())
}

func ConfirmationURL(ctx context.Context, contact *models.Contact, list *models.ContactList) (string, error) {
	return urls.TemporarySignedRoute(ctx, "confirmations.show", 7*24*time.Hour, "contact", contact.ID.String(), "contact_list", list.ID.String())
}

// MemberStatusOf is the contact's status on the list, or empty when they aren't on it.
func MemberStatusOf(ctx context.Context, list *models.ContactList, contactID uuid.UUID) (models.MemberStatus, error) {
	listed, err := model.Related[models.ListedContact](list, "contacts").Find(ctx, contactID)
	if db.IsNotFound(err) {
		return "", nil
	}

	return listed.Join.Status, err
}

func RecordConsent(ctx context.Context, contact *models.Contact, listID *uuid.UUID, consent Consent) error {
	record := models.ConsentRecord{
		WorkspaceID: contact.WorkspaceID,
		ContactID:   contact.ID,
		ListID:      listID,
		Kind:        consent.Kind,
		IP:          consent.IP,
		UserAgent:   consent.UserAgent,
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
	if (len(member.Attributes) > 0 && !reflect.DeepEqual(attributes, contact.Attributes.V)) || !equalName(name, contact.Name) {
		err = model.Update(ctx, &contact, db.Values{"name": name, "attributes": db.JSON[map[string]any]{V: attributes}})
	}

	return contact, created, err
}

func equalName(a, b *string) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func setStatus(ctx context.Context, list *models.ContactList, contactID uuid.UUID, exists bool, status models.MemberStatus) error {
	values := db.Values{"status": status, "subscribed_at": nil, "unsubscribed_at": nil}
	if status == models.MemberSubscribed {
		values["subscribed_at"] = date.Now(ctx)
	}

	if exists {
		return model.UpdateJoinRow(ctx, list, "contacts", contactID, values)
	}

	return model.AttachWith(ctx, list, "contacts", map[uuid.UUID]db.Values{contactID: values})
}

// FromLink is the contact and list the link names, with the contact's status there. A list of another workspace, or one
// the contact was never on, is a link that doesn't exist.
func FromLink(r *web.Request) (models.Contact, models.ContactList, models.MemberStatus, error) {
	contact, err := model.FromRoute[models.Contact](r, "contact")
	if err != nil {
		return contact, models.ContactList{}, "", err
	}
	list, err := model.FromRoute[models.ContactList](r, "contact_list")
	if err != nil {
		return contact, list, "", err
	}
	if list.WorkspaceID != contact.WorkspaceID {
		return contact, list, "", &web.Error{Status: http.StatusNotFound}
	}
	status, err := MemberStatusOf(r, &list, contact.ID)
	if err == nil && status == "" {
		err = &web.Error{Status: http.StatusNotFound}
	}

	return contact, list, status, err
}

// ConsentFrom records the subscriber's own action, with where it came from.
func ConsentFrom(r *web.Request, kind models.ConsentKind) Consent {
	return Consent{
		Kind:      kind,
		Attested:  true,
		IP:        new(r.IP()),
		UserAgent: new(r.Header.Get("User-Agent")),
	}
}
