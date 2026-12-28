package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

// Segment is a saved filter on a list, so a campaign can go to part of it.
type Segment struct {
	ID          uuid.UUID       `json:"id"`
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	ListID      uuid.UUID       `json:"list_id"`
	Name        string          `json:"name"`
	Filter      db.JSON[Filter] `json:"filter"`
	// Count is how many people it reached when last counted.
	Count     *int       `json:"count" db:"cached_count"`
	CountedAt *time.Time `json:"counted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`

	List *ContactList `json:"list,omitzero" model:"belongs_to"`
}

// Filter picks contacts by conditions, all or any of which must hold. A condition can be a group of its own.
type Filter struct {
	Match      Match       `json:"match"`
	Conditions []Condition `json:"conditions"`
}

type Match string

const (
	MatchAll Match = "all"
	MatchAny Match = "any"
)

// Condition compares one thing about a contact, such as {field: "attribute.plan", op: "is", value: "pro"}.
type Condition struct {
	Field string  `json:"field,omitempty"`
	Op    string  `json:"op,omitempty"`
	Value any     `json:"value,omitempty"`
	Group *Filter `json:"group,omitempty"`
}
