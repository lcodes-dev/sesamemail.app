package models

import (
	"time"

	"go.laravel.com/db"
	"uuid"
)

type Template struct {
	ID          uuid.UUID    `json:"id"`
	WorkspaceID uuid.UUID    `json:"workspace_id"`
	Name        string       `json:"name"`
	Slug        string       `json:"slug"`
	Kind        TemplateKind `json:"kind"`
	// Format is what it's written in. A Markdown template's HTML is made from its Markdown on every save.
	Format            TemplateFormat `json:"format" db:",default"`
	DraftVersionID    *uuid.UUID     `json:"draft_version_id"`
	ApprovedVersionID *uuid.UUID     `json:"approved_version_id"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`

	Workspace       *Workspace        `json:"workspace,omitzero" model:"belongs_to"`
	DraftVersion    *TemplateVersion  `json:"draft_version,omitzero" model:"belongs_to"`
	ApprovedVersion *TemplateVersion  `json:"approved_version,omitzero" model:"belongs_to"`
	Versions        []TemplateVersion `json:"versions,omitzero" model:"has_many"`
}

type TemplateKind string

const (
	TemplateMarketing     TemplateKind = "marketing"
	TemplateTransactional TemplateKind = "transactional"
)

type TemplateFormat string

const (
	FormatHTML     TemplateFormat = "html"
	FormatMarkdown TemplateFormat = "markdown"
)

// TemplateVersion is one save of a template; what somebody wrote in it never changes. A Markdown one's
// HTML follows the workspace's layout while it can still be sent.
type TemplateVersion struct {
	ID             uuid.UUID            `json:"id"`
	TemplateID     uuid.UUID            `json:"template_id"`
	WorkspaceID    uuid.UUID            `json:"workspace_id"`
	Number         int                  `json:"number"`
	Subject        string               `json:"subject"`
	HTML           string               `json:"html" db:"html"`
	Text           *string              `json:"text"`
	Markdown       *string              `json:"markdown"`
	CreatedByUser  *uuid.UUID           `json:"created_by_user"`
	CreatedByToken *uuid.UUID           `json:"created_by_token"`
	Source         VersionSource        `json:"source"`
	Note           *string              `json:"note"`
	Lint           db.JSON[[]LintIssue] `json:"lint"`
	CreatedAt      time.Time            `json:"created_at"`

	Author *User                `json:"author,omitzero" model:"belongs_to,foreign_key=created_by_user"`
	Token  *PersonalAccessToken `json:"token,omitzero" model:"belongs_to,foreign_key=created_by_token"`
}

type VersionSource string

const (
	SourceUI  VersionSource = "ui"
	SourceMCP VersionSource = "mcp"
)

type LintIssue struct {
	Level   LintLevel `json:"level"`
	Message string    `json:"message"`
}

type LintLevel string

const (
	LintError   LintLevel = "error"
	LintWarning LintLevel = "warning"
)

func (v *TemplateVersion) HasErrors() bool {
	for _, issue := range v.Lint.V {
		if issue.Level == LintError {
			return true
		}
	}

	return false
}

type TemplateApproval struct {
	ID                uuid.UUID  `json:"id"`
	TemplateID        uuid.UUID  `json:"template_id"`
	TemplateVersionID uuid.UUID  `json:"template_version_id"`
	ApprovedBy        *uuid.UUID `json:"approved_by"`
	CreatedAt         time.Time  `json:"created_at"`
}

// TemplateAssetDisk is where template images live: emails link to them, so the internet must be able to read it.
const TemplateAssetDisk = "public"

// TemplateAsset is an image uploaded for templates, stored once per workspace however many times it's uploaded.
type TemplateAsset struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Path        string     `json:"path"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	Bytes       int64      `json:"bytes"`
	SHA256      string     `json:"-" db:"sha256"`
	CreatedBy   *uuid.UUID `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}
