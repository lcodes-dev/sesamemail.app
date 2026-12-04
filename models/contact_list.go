package models

import (
	"time"

	"uuid"
)

type ContactList struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	DoubleOptIn bool      `json:"double_opt_in"`
	FromAddress *string   `json:"from_address"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Workspace     *Workspace      `json:"workspace,omitzero" model:"belongs_to"`
	Contacts      []ListedContact `json:"contacts,omitzero" model:"belongs_to_many,table=list_members,parent_column=list_id,related_column=contact_id"`
	ContactsCount *int            `json:"contacts_count,omitzero" model:"count"`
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
