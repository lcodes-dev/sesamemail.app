package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

// DmarcReport is what one mailbox provider says about the mail it got from a domain, usually over a day.
type DmarcReport struct {
	ID          uuid.UUID           `json:"id"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	Domain      string              `json:"domain"`
	Reporter    string              `json:"reporter"`
	ReportID    string              `json:"report_id"`
	BeganAt     time.Time           `json:"began_at"`
	EndedAt     time.Time           `json:"ended_at"`
	Rows        db.JSON[[]DmarcRow] `json:"rows"`
	CreatedAt   time.Time           `json:"created_at"`
}

// DmarcRow is mail from one server that did equally well. Source is who runs the server, as far as the report says.
type DmarcRow struct {
	Source string `json:"source"`
	IP     string `json:"ip"`
	Count  int64  `json:"count"`
	// Passed mail proved with DKIM or SPF that it's from the domain.
	Passed bool `json:"passed"`
}
