package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

type Contact struct {
	ID          uuid.UUID               `json:"id"`
	WorkspaceID uuid.UUID               `json:"workspace_id"`
	Email       string                  `json:"email"`
	Name        *string                 `json:"name"`
	Attributes  db.JSON[map[string]any] `json:"attributes" db:",default"`
	Status      ContactStatus           `json:"status" db:",default"`
	// LastEngagedAt is the latest open or click of a campaign email, kept past the events' retention.
	LastEngagedAt *time.Time `json:"last_engaged_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`

	Workspace *Workspace   `json:"workspace,omitzero" model:"belongs_to"`
	Lists     []ListedList `json:"lists,omitzero" model:"belongs_to_many,table=list_members,parent_column=contact_id,related_column=list_id"`
}

// ListedList is a list with one contact's place on it.
type ListedList struct {
	ContactList
	Join ListMember `json:"join" model:"join"`
}

type ContactStatus string

const (
	ContactActive     ContactStatus = "active"
	ContactBounced    ContactStatus = "bounced"
	ContactComplained ContactStatus = "complained"
)

// ConsentRecord is proof of how a contact joined or left a list. Rows are only ever added.
type ConsentRecord struct {
	ID          uuid.UUID                `json:"id"`
	WorkspaceID uuid.UUID                `json:"workspace_id"`
	ContactID   uuid.UUID                `json:"contact_id"`
	ListID      *uuid.UUID               `json:"list_id"`
	Kind        ConsentKind              `json:"kind"`
	IP          *string                  `json:"ip" db:"ip"`
	UserAgent   *string                  `json:"user_agent"`
	Detail      *db.JSON[map[string]any] `json:"detail"`
	CreatedAt   time.Time                `json:"created_at"`
}

type ConsentKind string

const (
	ConsentForm           ConsentKind = "form"
	ConsentAPI            ConsentKind = "api"
	ConsentImportAttested ConsentKind = "import_attested"
	ConsentConfirmed      ConsentKind = "confirmed"
	ConsentUnsubscribed   ConsentKind = "unsubscribed"
	ConsentAdmin          ConsentKind = "admin"
)
