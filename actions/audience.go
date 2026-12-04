package actions

import (
	"context"
	"maps"
	"reflect"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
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
	contact, err := upsertContact(ctx, list.WorkspaceID, member)
	if err != nil {
		return contact, "", err
	}
	current, err := MemberStatusOf(ctx, list, contact.ID)
	if err != nil {
		return contact, "", err
	}

	confirming := list.DoubleOptIn && !consent.Attested
	switch {
	case current == models.MemberSubscribed:
		return contact, current, nil
	case current == models.MemberPending && confirming:
		return contact, current, nil
	case confirming:
		return contact, models.MemberPending, setStatus(ctx, list, contact.ID, current != "", models.MemberPending)
	}

	if err := setStatus(ctx, list, contact.ID, current != "", models.MemberSubscribed); err != nil {
		return contact, "", err
	}

	return contact, models.MemberSubscribed, RecordConsent(ctx, &contact, &list.ID, consent)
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

func upsertContact(ctx context.Context, workspaceID uuid.UUID, member NewMember) (models.Contact, error) {
	email := strings.ToLower(strings.TrimSpace(member.Email))
	contact, _, err := model.FirstOrCreate[models.Contact](ctx,
		db.Values{"workspace_id": workspaceID, "email": email},
		db.Values{},
	)
	if err != nil {
		return contact, err
	}

	attributes := maps.Clone(contact.Attributes.V)
	if attributes == nil {
		attributes = map[string]any{}
	}
	maps.Copy(attributes, member.Attributes)
	name := contact.Name
	if strings.TrimSpace(member.Name) != "" {
		name = &member.Name
	}
	if (len(member.Attributes) > 0 && !reflect.DeepEqual(attributes, contact.Attributes.V)) || !equalName(name, contact.Name) {
		err = model.Update(ctx, &contact, db.Values{"name": name, "attributes": db.JSON[map[string]any]{V: attributes}})
	}

	return contact, err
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
