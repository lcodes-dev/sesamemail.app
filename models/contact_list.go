package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

type ContactList struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	DoubleOptIn bool      `json:"double_opt_in"`
	FromAddress *string   `json:"from_address"`
	// ArchiveSlug is where its published campaigns can be read, kept while the archive is off so links work again later.
	ArchiveSlug    *string `json:"archive_slug"`
	ArchiveEnabled bool    `json:"archive_enabled" db:",default"`
	// ArchiveIndexable lets search engines list the archive.
	ArchiveIndexable bool      `json:"archive_indexable" db:",default"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	Workspace *Workspace      `json:"workspace,omitzero" model:"belongs_to"`
	Segments  []Segment       `json:"segments,omitzero" model:"has_many,foreign_key=list_id"`
	Contacts  []ListedContact `json:"contacts,omitzero" model:"belongs_to_many,table=list_members,parent_column=list_id,related_column=contact_id"`
}

// ListMember is a contact's place on a list.
type ListMember struct {
	Status         MemberStatus `json:"status"`
	ConfirmSentAt  *time.Time   `json:"confirm_sent_at"`
	SubscribedAt   *time.Time   `json:"subscribed_at"`
	UnsubscribedAt *time.Time   `json:"unsubscribed_at"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

// ListedContact is a contact with its place on one list.
type ListedContact struct {
	Contact
	Join ListMember `json:"join" model:"join"`
}

type MemberStatus string

const (
	MemberPending      MemberStatus = "pending"
	MemberSubscribed   MemberStatus = "subscribed"
	MemberUnsubscribed MemberStatus = "unsubscribed"
)

// MemberStatusOf is the contact's status on the list, or empty when they aren't on it.
func MemberStatusOf(ctx context.Context, list *ContactList, contactID uuid.UUID) (MemberStatus, error) {
	listed, err := model.Related[ListedContact](list, "contacts").Find(ctx, contactID)
	if db.IsNotFound(err) {
		return "", nil
	}

	return listed.Join.Status, err
}
