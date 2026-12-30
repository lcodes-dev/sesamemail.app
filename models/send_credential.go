package models

import (
	"strings"
	"time"

	"go.laravel.com/str"
	"uuid"
)

type SendCredential struct {
	ID              uuid.UUID  `json:"id"`
	WorkspaceID     uuid.UUID  `json:"workspace_id"`
	AwsConnectionID uuid.UUID  `json:"aws_connection_id"`
	Name            string     `json:"name"`
	Region          string     `json:"region"`
	IAMUserName     string     `json:"iam_user_name" db:"iam_user_name"`
	AccessKeyID     string     `json:"access_key_id"`
	CreatedBy       *uuid.UUID `json:"created_by"`
	RevokedAt       *time.Time `json:"revoked_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

const sendUserNamePrefix = "sesame-send-"

// NewSendUserName returns an IAM username under the send user path, at most 64 characters long.
func NewSendUserName(workspaceSlug string) string {
	const maxSlugLength = 64 - len(sendUserNamePrefix) - 1 - 8
	slug := workspaceSlug
	if len(slug) > maxSlugLength {
		slug = strings.TrimRight(slug[:maxSlugLength], "-")
	}
	suffix := strings.ToLower(str.Random(8))
	if slug == "" {
		return sendUserNamePrefix + suffix
	}

	return sendUserNamePrefix + slug + "-" + suffix
}
