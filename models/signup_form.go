package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

// SignupForm lets people join a list from a page of its own, or from the customer's site.
type SignupForm struct {
	ID          uuid.UUID               `json:"id"`
	WorkspaceID uuid.UUID               `json:"workspace_id"`
	ListID      uuid.UUID               `json:"list_id"`
	Enabled     bool                    `json:"enabled"`
	Settings    db.JSON[SignupSettings] `json:"settings"`
	// AllowedOrigins are the sites whose scripts may post to it. A plain HTML form works from anywhere.
	AllowedOrigins db.JSON[[]string] `json:"allowed_origins"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`

	Workspace *Workspace   `json:"workspace,omitzero" model:"belongs_to"`
	List      *ContactList `json:"list,omitzero" model:"belongs_to,foreign_key=list_id"`
}

type SignupSettings struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	AskName     bool   `json:"ask_name"`
	// Fields are what else it asks for, kept as attributes of the contact.
	Fields  []SignupField `json:"fields"`
	Consent string        `json:"consent"`
	Success string        `json:"success"`
}

type SignupField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}
