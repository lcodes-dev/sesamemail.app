package models

import (
	"time"

	"uuid"
)

type Sender struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	IdentityID  uuid.UUID `json:"identity_id"`
	LocalPart   string    `json:"local_part"`
	ReplyTo     *string   `json:"reply_to"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
	Identity  *Identity  `json:"identity,omitzero" model:"belongs_to"`
}
