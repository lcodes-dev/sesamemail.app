package models

import (
	"context"
	"database/sql"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/aws"
)

type ConnectionRegion struct {
	ID                uuid.UUID         `json:"id"`
	AwsConnectionID   uuid.UUID         `json:"aws_connection_id"`
	WorkspaceID       uuid.UUID         `json:"workspace_id"`
	Region            string            `json:"region"`
	Status            RegionStatus      `json:"status"`
	WiringStatus      WiringStatus      `json:"wiring_status"`
	WiringError       *string           `json:"wiring_error"`
	TopicARN          *string           `json:"topic_arn" db:"topic_arn"`
	QueueURL          *string           `json:"queue_url" db:"queue_url"`
	QueueARN          *string           `json:"queue_arn" db:"queue_arn"`
	SubscriptionARN   *string           `json:"subscription_arn" db:"subscription_arn"`
	ConfigSet         *string           `json:"config_set"`
	MktgConfigSet     *string           `json:"mktg_config_set"`
	EnforcementStatus *string           `json:"enforcement_status"`
	SendingEnabled    bool              `json:"sending_enabled" db:",default"`
	Max24h            float64           `json:"max_24h" db:"max_24h,default"`
	MaxRate           float64           `json:"max_rate" db:",default"`
	NextSendAt        *time.Time        `json:"-"`
	Sent24h           float64           `json:"sent_24h" db:"sent_24h,default"`
	QuotaCheckedAt    *time.Time        `json:"quota_checked_at"`
	PaMailType        *aws.MailType     `json:"pa_mail_type"`
	PaWebsiteURL      *string           `json:"pa_website_url" db:"pa_website_url"`
	PaUseCase         *string           `json:"pa_use_case"`
	PaCaseID          *string           `json:"pa_case_id"`
	PaReviewStatus    *aws.ReviewStatus `json:"pa_review_status"`
	PaRequestedAt     *time.Time        `json:"pa_requested_at"`
	LastEventAt       *time.Time        `json:"last_event_at"`
	ReceivingStatus   *WiringStatus     `json:"receiving_status"`
	ReceivingError    *string           `json:"receiving_error"`
	InboundBucket     *string           `json:"inbound_bucket"`
	InboundTopicARN   *string           `json:"inbound_topic_arn" db:"inbound_topic_arn"`
	InboundQueueURL   *string           `json:"inbound_queue_url" db:"inbound_queue_url"`
	InboundRuleSet    *string           `json:"inbound_rule_set"`
	ArchivedAt        *time.Time        `json:"archived_at"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`

	AwsConnection *AwsConnection `json:"aws_connection,omitzero" model:"belongs_to"`
	Workspace     *Workspace     `json:"workspace,omitzero" model:"belongs_to"`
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

// ReadyRegion accepts only the workspace's regions that are wired and in use.
func ReadyRegion(workspace *Workspace) model.ExistsRule[ConnectionRegion] {
	return model.Exists[ConnectionRegion]("region").
		Where("workspace_id", workspace.ID).
		Where("wiring_status", WiringReady).
		WhereGroup(func(q *model.Builder[ConnectionRegion]) *model.Builder[ConnectionRegion] {
			return q.WhereNull("archived_at")
		})
}

func (r *ConnectionRegion) Target() aws.Target {
	return aws.Target{Connection: r.AwsConnectionID, Region: r.Region}
}

// SendInterval is the time between two sends in the region: Sesame keeps to a share of the account's SES rate,
// leaving the rest to anything else in the account.
func (r *ConnectionRegion) SendInterval(ctx context.Context) (time.Duration, error) {
	fraction, err := Policy[float64](ctx, "send.account_rate_fraction")
	if err != nil {
		return 0, err
	}

	return time.Duration(float64(time.Second) / max(r.MaxRate*fraction, 0.1)), nil
}

// ReserveSendSlot books the region's next send slot.
func (r *ConnectionRegion) ReserveSendSlot(ctx context.Context) (time.Time, error) {
	interval, err := r.SendInterval(ctx)
	if err != nil {
		return time.Time{}, err
	}

	return r.ReserveSendSlots(ctx, 1, interval)
}

// ReserveSendSlots books n sends in the region, interval apart, and returns when the first may go. It is one
// statement, so concurrent callers never get the same slot. A region that was idle may send a second's worth at
// once, as SES allows.
func (r *ConnectionRegion) ReserveSendSlots(ctx context.Context, n int, interval time.Duration) (time.Time, error) {
	now := date.Now(ctx)
	booked := time.Duration(n) * interval
	slots, err := db.Select[time.Time](ctx, `
		update connection_regions
		set next_send_at = greatest(coalesce(next_send_at, ?), ?) + ? * interval '1 microsecond'
		where id = ?
		returning next_send_at - ? * interval '1 microsecond'`,
		now, now.Add(-time.Second), booked.Microseconds(), r.ID, booked.Microseconds())
	if err != nil {
		return time.Time{}, err
	}
	if len(slots) == 0 {
		return time.Time{}, sql.ErrNoRows
	}

	return slots[0], nil
}
