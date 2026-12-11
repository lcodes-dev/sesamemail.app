package models

import (
	"context"
	"slices"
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
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Plan        Plan      `json:"plan"`
	Interval    Interval  `json:"interval"`
	// PreviousPlan is what was paid for until PreviousPlanUntil: a cheaper plan takes effect at once on Creem.
	PreviousPlan        *Plan              `json:"previous_plan"`
	PreviousPlanUntil   *time.Time         `json:"previous_plan_until"`
	Status              SubscriptionStatus `json:"status"`
	CreemSubscriptionID *string            `json:"creem_subscription_id"`
	CreemCustomerID     *string            `json:"creem_customer_id"`
	ProductID           string             `json:"product_id"`
	CurrentPeriodStart  *time.Time         `json:"current_period_start"`
	CurrentPeriodEnd    *time.Time         `json:"current_period_end"`
	PastDueSince        *time.Time         `json:"past_due_since"`
	LastEventAt         *time.Time         `json:"-"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
}

// Plan is Send with any of the Inbox and Marketing add-ons; both together are Engage.
type Plan string

const (
	PlanSend          Plan = "send"
	PlanSendInbox     Plan = "send_inbox"
	PlanSendMarketing Plan = "send_marketing"
	PlanEngage        Plan = "engage"
)

var Plans = []Plan{PlanSend, PlanSendInbox, PlanSendMarketing, PlanEngage}

func PlanWith(inbox, marketing bool) Plan {
	switch {
	case inbox && marketing:
		return PlanEngage
	case inbox:
		return PlanSendInbox
	case marketing:
		return PlanSendMarketing
	}

	return PlanSend
}

// Feature is what the Inbox and Marketing add-ons unlock on top of Send.
type Feature string

const (
	Marketing Feature = "marketing"
	Mailboxes Feature = "mailboxes"
)

var Features = []Feature{Marketing, Mailboxes}

func (p Plan) Includes(feature Feature) bool {
	switch feature {
	case Marketing:
		return p == PlanSendMarketing || p == PlanEngage
	case Mailboxes:
		return p == PlanSendInbox || p == PlanEngage
	}

	return false
}

// Price is in whole dollars; Creem's products carry the same prices.
func (p Plan) Price(interval Interval) int {
	monthly := map[Plan]int{PlanSend: 5, PlanSendInbox: 15, PlanSendMarketing: 25, PlanEngage: 30}[p]
	if interval == Yearly {
		return monthly * 10
	}

	return monthly
}

func (p Plan) YearlyCost(interval Interval) int {
	if interval == Monthly {
		return p.Price(interval) * 12
	}

	return p.Price(interval)
}

type Interval string

const (
	Monthly Interval = "monthly"
	Yearly  Interval = "yearly"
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

// Includes says whether the plan, or one it was downgraded from this period, includes the feature.
func (s *BillingSubscription) Includes(ctx context.Context, feature Feature) bool {
	paidFor := s.PreviousPlan != nil && s.PreviousPlanUntil != nil &&
		s.PreviousPlan.Includes(feature) && date.Now(ctx).Before(*s.PreviousPlanUntil)

	return s.AllowsSending(ctx) && (s.Plan.Includes(feature) || paidFor)
}

// KeepsUntilPeriodEnd is the previous plan to record when the plan changes to plan: a feature given up stays until
// the paid period ends.
func (s *BillingSubscription) KeepsUntilPeriodEnd(ctx context.Context, plan Plan) (*Plan, *time.Time) {
	loses := slices.ContainsFunc(Features, func(feature Feature) bool {
		return s.Includes(ctx, feature) && !plan.Includes(feature)
	})
	if !loses || s.CurrentPeriodEnd == nil {
		return s.PreviousPlan, s.PreviousPlanUntil
	}
	if s.PreviousPlanUntil != nil && date.Now(ctx).Before(*s.PreviousPlanUntil) {
		return s.PreviousPlan, s.CurrentPeriodEnd
	}
	current := s.Plan

	return &current, s.CurrentPeriodEnd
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

// ManageBilling is subscribing, and opening Creem's portal to change the card or cancel.
func ManageBilling(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only the owner manages billing.", Owner)
}
