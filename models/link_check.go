package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"

	"app/links"
)

// LinkCheck is the latest check of the links in one version of an email, which every campaign sending it shares.
type LinkCheck struct {
	ID                uuid.UUID               `json:"id"`
	WorkspaceID       uuid.UUID               `json:"workspace_id"`
	TemplateVersionID uuid.UUID               `json:"template_version_id"`
	Broken            int                     `json:"broken"`
	Warnings          int                     `json:"warnings"`
	Results           db.JSON[[]links.Result] `json:"results"`
	// Notes are what's off about the UTM tags written into the email.
	Notes db.JSON[[]string] `json:"notes"`
	// CheckedAt is empty while the first check runs.
	CheckedAt *time.Time `json:"checked_at"`
	// StartedAt is when the check that's running began.
	StartedAt *time.Time `json:"started_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
