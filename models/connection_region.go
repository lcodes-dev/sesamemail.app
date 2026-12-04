package models

import (
	"time"

	"go.laravel.com/auth"
	"uuid"

	"app/services/aws"
)

type ConnectionRegion struct {
	ID                uuid.UUID         `json:"id"`
	AwsConnectionID   uuid.UUID         `json:"aws_connection_id"`
	Region            string            `json:"region"`
	Status            RegionStatus      `json:"status"`
	WiringStatus      WiringStatus      `json:"wiring_status"`
	WiringError       *string           `json:"wiring_error"`
	TopicARN          *string           `json:"topic_arn" db:"topic_arn"`
	QueueURL          *string           `json:"queue_url" db:"queue_url"`
	QueueARN          *string           `json:"queue_arn" db:"queue_arn"`
	SubscriptionARN   *string           `json:"subscription_arn" db:"subscription_arn"`
	EnforcementStatus *string           `json:"enforcement_status"`
	SendingEnabled    bool              `json:"sending_enabled" db:",default"`
	Max24h            float64           `json:"max_24h" db:"max_24h,default"`
	MaxRate           float64           `json:"max_rate" db:",default"`
	Sent24h           float64           `json:"sent_24h" db:"sent_24h,default"`
	QuotaCheckedAt    *time.Time        `json:"quota_checked_at"`
	PaMailType        *aws.MailType     `json:"pa_mail_type"`
	PaWebsiteURL      *string           `json:"pa_website_url" db:"pa_website_url"`
	PaUseCase         *string           `json:"pa_use_case"`
	PaCaseID          *string           `json:"pa_case_id"`
	PaReviewStatus    *aws.ReviewStatus `json:"pa_review_status"`
	PaRequestedAt     *time.Time        `json:"pa_requested_at"`
	LastEventAt       *time.Time        `json:"last_event_at"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`

	AwsConnection    *AwsConnection    `json:"aws_connection,omitzero" model:"belongs_to"`
	WorkspaceRegions []WorkspaceRegion `json:"workspace_regions,omitzero" model:"has_many"`
}

type RegionStatus string

const (
	RegionEnabling   RegionStatus = "enabling"
	RegionSandbox    RegionStatus = "sandbox"
	RegionReview     RegionStatus = "review"
	RegionProduction RegionStatus = "production"
	RegionFailed     RegionStatus = "failed"
)

type WiringStatus string

const (
	WiringPending WiringStatus = "pending"
	WiringReady   WiringStatus = "ready"
	WiringFailed  WiringStatus = "failed"
)

func RegionStatusOf(account aws.SesAccount) RegionStatus {
	switch {
	case account.ProductionAccess:
		return RegionProduction
	case account.Review != nil && account.Review.Status == aws.ReviewPending:
		return RegionReview
	}

	return RegionSandbox
}

func RequestProductionAccess(workspace *Workspace) auth.Ability[User] {
	return byoOnly(workspace, roleAbility(workspace, "Only owners, admins and developers can request production access.", Owner, Admin, Developer))
}

func (r *ConnectionRegion) Target() aws.Target {
	return aws.Target{Connection: r.AwsConnectionID, Region: r.Region}
}
