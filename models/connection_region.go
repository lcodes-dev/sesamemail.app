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
	"app/dns"
)

type ConnectionRegion struct {
	ID                uuid.UUID    `json:"id"`
	AwsConnectionID   uuid.UUID    `json:"aws_connection_id"`
	WorkspaceID       uuid.UUID    `json:"workspace_id"`
	Region            string       `json:"region"`
	Status            RegionStatus `json:"status"`
	WiringStatus      WiringStatus `json:"wiring_status"`
	WiringError       *string      `json:"wiring_error"`
	TopicARN          *string      `json:"topic_arn" db:"topic_arn"`
	SubscriptionARN   *string      `json:"subscription_arn" db:"subscription_arn"`
	ConfigSet         *string      `json:"config_set"`
	MktgConfigSet     *string      `json:"mktg_config_set"`
	EnforcementStatus *string      `json:"enforcement_status"`
	SendingEnabled    bool         `json:"sending_enabled" db:",default"`
	Max24h            float64      `json:"max_24h" db:"max_24h,default"`
	MaxRate           float64      `json:"max_rate" db:",default"`
	NextSendAt        *time.Time   `json:"-"`
	// BlockedUntil is when to try SES again after it refused every send of the region: a used-up daily quota or
	// sending paused by AWS.
	BlockedUntil   *time.Time        `json:"blocked_until"`
	Sent24h        float64           `json:"sent_24h" db:"sent_24h,default"`
	QuotaCheckedAt *time.Time        `json:"quota_checked_at"`
	PaMailType     *aws.MailType     `json:"pa_mail_type"`
	PaWebsiteURL   *string           `json:"pa_website_url" db:"pa_website_url"`
	PaUseCase      *string           `json:"pa_use_case"`
	PaCaseID       *string           `json:"pa_case_id"`
	PaReviewStatus *aws.ReviewStatus `json:"pa_review_status"`
	PaRequestedAt  *time.Time        `json:"pa_requested_at"`
	PaRequestedBy  *uuid.UUID        `json:"-"`
	// PaContact is the address AWS sends its questions about the request to.
	PaContact *string `json:"pa_contact"`
	// PaRemindedAt is when Sesame told the requester that AWS still hadn't decided.
	PaRemindedAt    *time.Time    `json:"pa_reminded_at"`
	LastEventAt     *time.Time    `json:"last_event_at"`
	ReceivingStatus *WiringStatus `json:"receiving_status"`
	ReceivingError  *string       `json:"receiving_error"`
	InboundBucket   *string       `json:"inbound_bucket"`
	InboundTopicARN *string       `json:"inbound_topic_arn" db:"inbound_topic_arn"`
	InboundRuleSet  *string       `json:"inbound_rule_set"`
	// InboundKeepDays is how long the bucket was last told to keep received email.
	InboundKeepDays *int32 `json:"-"`
	// InboundCheckedAt is up to when every email in the bucket is known to have been handled.
	InboundCheckedAt *time.Time `json:"-"`
	// DedicatedPool is the pool of the customer's own IPs campaigns go out from, or nil on the shared ones.
	DedicatedPool  *string            `json:"dedicated_pool"`
	DedicatedSince *time.Time         `json:"dedicated_since"`
	DedicatedIPs   *db.JSON[[]string] `json:"dedicated_ips" db:"dedicated_ips"`
	// Listings are the block lists its dedicated IPs or domains were on when last checked.
	Listings          *db.JSON[[]dns.Listing] `json:"listings"`
	ListingsCheckedAt *time.Time              `json:"listings_checked_at"`
	// EveryRegion lets SES deliver campaigns from shared IPs of other regions too.
	EveryRegion bool `json:"every_region" db:",default"`
	// ChecksAddresses is SES's own paid address check, on campaigns.
	ChecksAddresses bool       `json:"checks_addresses" db:",default"`
	ArchivedAt      *time.Time `json:"archived_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	AwsConnection *AwsConnection `json:"aws_connection,omitzero" model:"belongs_to"`
	Workspace     *Workspace     `json:"workspace,omitzero" model:"belongs_to"`
}

type RegionStatus string

const (
	RegionSandbox    RegionStatus = "sandbox"
	RegionReview     RegionStatus = "review"
	RegionProduction RegionStatus = "production"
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

// ActiveRegions keeps only regions currently in use (not archived).
func ActiveRegions(q *model.Builder[ConnectionRegion]) *model.Builder[ConnectionRegion] {
	return q.WhereNull("archived_at")
}

// Active filters ConnectionRegion relationships to regions currently in use.
func (ConnectionRegion) Active(q *model.Builder[ConnectionRegion]) *model.Builder[ConnectionRegion] {
	return ActiveRegions(q)
}

// ReadyRegion accepts only the workspace's regions that are wired and in use.
func ReadyRegion(workspace *Workspace) model.ExistsRule[ConnectionRegion] {
	return model.Exists[ConnectionRegion]("region").
		Where("workspace_id", workspace.ID).
		Where("wiring_status", WiringReady).
		WhereGroup(ActiveRegions)
}

func (r *ConnectionRegion) Target() aws.Target {
	return aws.Target{Connection: r.AwsConnectionID, Region: r.Region}
}

// EffectiveRate is Sesame's share of the region's SES send rate (emails/second).
func (r *ConnectionRegion) EffectiveRate(ctx context.Context) (float64, error) {
	fraction, err := Policy[float64](ctx, PolicySendAccountRateFraction)
	if err != nil {
		return 0, err
	}

	return r.MaxRate * fraction, nil
}

// SendInterval is the time between two sends in the region: Sesame keeps to a share of the account's SES rate,
// leaving the rest to anything else in the account.
func (r *ConnectionRegion) SendInterval(ctx context.Context) (time.Duration, error) {
	rate, err := r.EffectiveRate(ctx)
	if err != nil {
		return 0, err
	}

	return time.Duration(float64(time.Second) / max(rate, 0.1)), nil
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

// Blocked says whether SES refused the region's sends recently enough that Sesame still waits.
func (r *ConnectionRegion) Blocked(now time.Time) bool {
	return r.BlockedUntil != nil && r.BlockedUntil.After(now)
}

// QuotaUsedUp says whether the region sent its 24-hour quota, as far as Sesame knows.
func (r *ConnectionRegion) QuotaUsedUp() bool {
	return r.Sent24h >= r.Max24h
}

// Block holds the region's sends until then. sendingOff also marks sending as turned off by AWS, until the next
// quota refresh reads it back on.
func (r *ConnectionRegion) Block(ctx context.Context, until time.Time, sendingOff bool) error {
	values := db.Values{"blocked_until": until}
	if sendingOff {
		values["sending_enabled"] = false
	}

	return model.Update(ctx, r, values)
}

// CountTowardQuota adds n sends to the region's 24-hour count, so sends between two quota refreshes count too. It
// reports false, counting nothing, when they would go over the quota or the region is blocked.
func (r *ConnectionRegion) CountTowardQuota(ctx context.Context, n int) (bool, error) {
	now := date.Now(ctx)
	counted, err := db.Exec(ctx, `
		update connection_regions set sent_24h = sent_24h + ?
		where id = ? and sent_24h + ? <= max_24h and (blocked_until is null or blocked_until <= ?)`,
		n, r.ID, n, now)
	if err != nil {
		return false, err
	}
	rows, err := counted.RowsAffected()
	if err != nil || rows == 0 {
		return false, err
	}
	r.Sent24h += float64(n)

	return true, nil
}
