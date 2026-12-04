package models

import (
	"time"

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
	Error       *string      `json:"error"`
	CreatedBy   *uuid.UUID   `json:"created_by"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	FinishedAt  *time.Time   `json:"finished_at"`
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
