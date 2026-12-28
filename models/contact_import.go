package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

type ContactImport struct {
	ID          uuid.UUID    `json:"id"`
	WorkspaceID uuid.UUID    `json:"workspace_id"`
	ListID      uuid.UUID    `json:"list_id"`
	Filename    string       `json:"filename"`
	Attested    bool         `json:"attested"`
	Status      ImportStatus `json:"status"`
	Total       int          `json:"total"`
	Imported    int          `json:"imported"`
	Updated     int          `json:"updated"`
	Invalid     int          `json:"invalid"`
	Duplicates  int          `json:"duplicates"`
	Suppressed  int          `json:"suppressed"`
	// Checked imports leave out mistyped, thrown-away and unreachable addresses, counted in Flagged with a few to look at.
	Checked         bool               `json:"checked"`
	Flagged         int                `json:"flagged" db:",default"`
	FlaggedExamples *db.JSON[[]string] `json:"flagged_examples"`
	Error           *string            `json:"error"`
	CreatedBy       *uuid.UUID         `json:"created_by"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	FinishedAt      *time.Time         `json:"finished_at"`
}

type ImportStatus string

const (
	ImportQueued  ImportStatus = "queued"
	ImportRunning ImportStatus = "running"
	ImportDone    ImportStatus = "done"
	ImportFailed  ImportStatus = "failed"
)

// Path is where the uploaded file waits for the job; it's deleted once the import ends.
func (i *ContactImport) Path() string {
	return "imports/" + i.ID.String() + ".csv"
}
