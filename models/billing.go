package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// BillingGrace is how long a workspace keeps sending after a payment fails.
const BillingGrace = 7 * 24 * time.Hour

// BillingSubscription is a workspace's Creem subscription, kept in step by Creem's webhooks.
type BillingSubscription struct {
	ID                  uuid.UUID          `json:"id"`
	WorkspaceID         uuid.UUID          `json:"workspace_id"`
	Plan                Plan               `json:"plan"`
	Status              SubscriptionStatus `json:"status"`
	CreemSubscriptionID *string            `json:"creem_subscription_id"`
	CreemCustomerID     *string            `json:"creem_customer_id"`
	ProductID           string             `json:"product_id"`
	CurrentPeriodStart  *time.Time         `json:"current_period_start"`
	CurrentPeriodEnd    *time.Time         `json:"current_period_end"`
	PastDueSince        *time.Time         `json:"past_due_since"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
}

type Plan string

const (
	PlanOwnAWS  Plan = "own_aws"
	PlanManaged Plan = "managed"
)

// SubscriptionStatus is Creem's subscription status, plus disputed once a payment is disputed.
type SubscriptionStatus string

const (
	SubscriptionActive          SubscriptionStatus = "active"
	SubscriptionTrialing        SubscriptionStatus = "trialing"
	SubscriptionPastDue         SubscriptionStatus = "past_due"
	SubscriptionUnpaid          SubscriptionStatus = "unpaid"
	SubscriptionPaused          SubscriptionStatus = "paused"
	SubscriptionScheduledCancel SubscriptionStatus = "scheduled_cancel"
	SubscriptionCanceled        SubscriptionStatus = "canceled"
	SubscriptionExpired         SubscriptionStatus = "expired"
	SubscriptionDisputed        SubscriptionStatus = "disputed"
)

func (s SubscriptionStatus) IsLate() bool {
	return s == SubscriptionPastDue || s == SubscriptionUnpaid
}

func SubscriptionOf(ctx context.Context, workspaceID uuid.UUID) (*BillingSubscription, error) {
	subscription, err := model.Query[BillingSubscription]().WhereEq("workspace_id", workspaceID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &subscription, err
}

func (s *BillingSubscription) AllowsSending(ctx context.Context) bool {
	now := date.Now(ctx)
	switch s.Status {
	case SubscriptionActive, SubscriptionTrialing, SubscriptionScheduledCancel:
		return true
	case SubscriptionPastDue, SubscriptionUnpaid:
		return s.PastDueSince != nil && now.Before(s.PastDueSince.Add(BillingGrace))
	case SubscriptionCanceled:
		return s.CurrentPeriodEnd != nil && now.Before(*s.CurrentPeriodEnd)
	}

	return false
}

// UsageRecord counts one admitted send of a managed workspace until it's reported to Creem's meter.
type UsageRecord struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Reference   uuid.UUID  `json:"reference"`
	Emails      int32      `json:"emails"`
	ReportID    *uuid.UUID `json:"report_id"`
	ReportedAt  *time.Time `json:"reported_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// ManageBilling is subscribing, and opening Creem's portal to change the card or cancel.
func ManageBilling(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only the owner manages billing.", Owner)
}
