// Package billing charges for Sesame through Creem: subscriptions and whether a workspace may send.
package billing

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"uuid"

	"app/models"
	"app/notifications"
	"app/services"
)

// MarketingRequired is why a workspace without the Marketing add-on can't run campaigns.
const MarketingRequired = "Campaigns need the Marketing add-on. Its owner can add it in Settings."

// Required is why a workspace without a subscription in good standing can't send.
const Required = "This workspace needs an active subscription to send. Its owner can set one up in Settings."

// TrialDays is the length of the free trial, in days.
const TrialDays = int(models.Trial / (24 * time.Hour))

const reminder = 48 * time.Hour

// Summary is what Overview and Settings show about the workspace's plan.
type Summary struct {
	Subscription *models.BillingSubscription `json:"subscription"`
	Trial        *Trial                      `json:"trial"`
	Subscribed   bool                        `json:"subscribed"`
	CanSend      bool                        `json:"can_send"`
	// Owner is who teammates ask to choose or change the plan.
	Owner string `json:"owner"`
	// UnfinishedCheckout is a checkout the owner started and left without paying.
	UnfinishedCheckout bool `json:"unfinished_checkout"`
	// PlansSoon says plans can't be bought yet, so the trial runs on until they can.
	PlansSoon bool `json:"plans_soon"`
}

// Trial is the workspace's free trial, until it first subscribes.
type Trial struct {
	EndsAt   time.Time `json:"ends_at"`
	DaysLeft int       `json:"days_left"`
	Ended    bool      `json:"ended"`
	// Extended is a trial kept running past its end because plans can't be bought yet.
	Extended bool `json:"extended"`
}

func Enabled(ctx context.Context) bool {
	return services.From(ctx).Creem.Enabled
}

// PlansSoon says plans can't be bought yet. Until they can, no trial ends.
func PlansSoon(ctx context.Context) bool {
	return Enabled(ctx) && services.From(ctx).Creem.PlansSoon
}

func inTrial(ctx context.Context, workspace *models.Workspace) bool {
	return workspace.InTrial(ctx) || (PlansSoon(ctx) && workspace.TrialEndsAt != nil)
}

// Gate is what the workspace's plan lets it do right now. Everything is open during the trial and when billing is
// off.
type Gate struct {
	sending bool
	locked  []models.Feature
}

// GateOf reads the workspace's subscription once, for every check a request or a tick makes.
func GateOf(ctx context.Context, workspace *models.Workspace) (Gate, error) {
	if !Enabled(ctx) || inTrial(ctx, workspace) {
		return Gate{sending: true, locked: []models.Feature{}}, nil
	}
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil {
		return Gate{}, err
	}
	gate := Gate{sending: subscription != nil && subscription.AllowsSending(ctx), locked: []models.Feature{}}
	for _, feature := range models.Features {
		if subscription == nil || !subscription.Includes(ctx, feature) {
			gate.locked = append(gate.locked, feature)
		}
	}

	return gate, nil
}

func (g Gate) CanSend() bool { return g.sending }

// Has says whether the workspace may use an add-on's feature.
func (g Gate) Has(feature models.Feature) bool { return !slices.Contains(g.locked, feature) }

// Locked lists the add-ons' features the workspace may not use.
func (g Gate) Locked() []models.Feature { return g.locked }

func SummaryOf(ctx context.Context, workspace *models.Workspace) (*Summary, error) {
	if !Enabled(ctx) {
		return nil, nil
	}
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}
	subscribed := subscription != nil && subscription.AllowsSending(ctx)
	var trial *Trial
	if subscription == nil && workspace.TrialEndsAt != nil {
		trial = trialEnding(ctx, *workspace.TrialEndsAt)
		if PlansSoon(ctx) {
			trial.Ended, trial.Extended = false, true
		}
	}
	owners, err := models.MembersWithRoles(ctx, workspace, models.Owner)
	if err != nil {
		return nil, err
	}
	owner := ""
	if len(owners) > 0 {
		owner = owners[0].Name
	}
	unfinished := false
	if workspace.PendingCheckoutID != nil {
		unfinished, err = unfinishedCheckout(ctx, workspace, subscription)
		if err != nil {
			return nil, err
		}
	}

	return &Summary{
		Subscription:       subscription,
		Trial:              trial,
		Subscribed:         subscribed,
		CanSend:            subscribed || inTrial(ctx, workspace),
		Owner:              owner,
		UnfinishedCheckout: unfinished,
		PlansSoon:          PlansSoon(ctx),
	}, nil
}

// unfinishedCheckout asks Creem about the checkout the owner last started, only while one is pending and briefly
// cached. It's forgotten once a subscription arrives or after a week.
func unfinishedCheckout(ctx context.Context, workspace *models.Workspace, subscription *models.BillingSubscription) (bool, error) {
	if workspace.PendingCheckoutID == nil || *workspace.PendingCheckoutID == "" || workspace.PendingCheckoutAt == nil {
		return false, nil
	}
	started := *workspace.PendingCheckoutAt
	if (subscription != nil && subscription.AllowsSending(ctx)) || date.Now(ctx).Sub(started) > 7*24*time.Hour {
		return false, ForgetCheckout(ctx, workspace)
	}

	id := *workspace.PendingCheckoutID
	status, err := cache.Remember(ctx, "creem-checkout:"+id, 2*time.Minute, func(ctx context.Context) (string, error) {
		checkout, err := client(ctx).Query(url.Values{"checkout_id": {id}}).GetJSON[struct {
			Status string `json:"status"`
		}](ctx, "/v1/checkouts")
		return checkout.Status, err
	})
	if err != nil {
		slog.WarnContext(ctx, "couldn't ask Creem about a checkout", "checkout", id, "error", err)
		return false, nil
	}

	return status == "pending" || status == "expired", nil
}

// ForgetCheckout stops pointing out the workspace's unfinished checkout.
func ForgetCheckout(ctx context.Context, workspace *models.Workspace) error {
	return model.Update(ctx, workspace, db.Values{"pending_checkout_id": nil, "pending_checkout_at": nil})
}

func trialEnding(ctx context.Context, endsAt time.Time) *Trial {
	left := endsAt.Sub(date.Now(ctx))
	days := int((left + 12*time.Hour) / (24 * time.Hour))

	return &Trial{EndsAt: endsAt, DaysLeft: min(max(days, 0), TrialDays), Ended: left <= 0}
}

// Checkout starts a Creem checkout for the plan and returns where to send the owner.
func Checkout(
	ctx context.Context, workspace *models.Workspace, owner *models.User, plan models.Plan, interval models.Interval,
	successURL string,
) (string, error) {
	product, err := productFor(ctx, plan, interval)
	if err != nil {
		return "", err
	}

	request := map[string]any{
		"product_id":  product,
		"request_id":  str.UUID7(),
		"customer":    map[string]string{"email": owner.Email},
		"success_url": successURL,
		"metadata":    map[string]any{"workspace_id": workspace.ID},
	}
	if days := trialDaysLeft(ctx, workspace); days > 0 {
		request["trial_period_days"] = days
	}
	response, err := client(ctx).JSON(request).PostJSON[struct {
		ID  string `json:"id"`
		URL string `json:"checkout_url"`
	}](ctx, "/v1/checkouts")
	if err != nil {
		return "", err
	}

	if response.ID != "" {
		if err := model.Update(ctx, workspace, db.Values{
			"pending_checkout_id": response.ID, "pending_checkout_at": date.Now(ctx),
		}); err != nil {
			return "", err
		}
	}

	return response.URL, nil
}

// trialDaysLeft is the free time Creem gives a checkout made during the trial, so its first charge lands when the
// trial ends rather than when the plan is chosen. Rounded up: the owner is never charged before the end.
func trialDaysLeft(ctx context.Context, workspace *models.Workspace) int {
	if workspace.TrialEndsAt == nil {
		return 0
	}
	left := workspace.TrialEndsAt.Sub(date.Now(ctx))
	if left <= 0 {
		return 0
	}

	return int((left + 24*time.Hour - 1) / (24 * time.Hour))
}

// ChangePlan moves the subscription to another plan or interval: a dearer one is charged now, prorated, and a
// cheaper one from the next charge.
func ChangePlan(ctx context.Context, subscription *models.BillingSubscription, plan models.Plan, interval models.Interval) error {
	if subscription.CreemSubscriptionID == nil {
		return errors.New("the subscription isn't on Creem")
	}
	product, err := productFor(ctx, plan, interval)
	if err != nil {
		return err
	}
	behavior := "proration-none"
	if plan.YearlyCost(interval) > subscription.Plan.YearlyCost(subscription.Interval) {
		behavior = "proration-charge-immediately"
	}

	path := "/v1/subscriptions/" + url.PathEscape(*subscription.CreemSubscriptionID) + "/upgrade"
	if _, err := client(ctx).JSON(map[string]string{"product_id": product, "update_behavior": behavior}).Post(ctx, path); err != nil {
		return err
	}

	// Lock workspaces before billing_subscriptions to match webhook handling.
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		if _, err := model.Query[models.Workspace]().WhereEq("id", subscription.WorkspaceID).LockForUpdate().First(ctx); err != nil {
			return err
		}
		fresh, err := model.Query[models.BillingSubscription]().WhereEq("id", subscription.ID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		previousPlan, previousPlanUntil := fresh.KeepsUntilPeriodEnd(ctx, plan)
		if err := model.Update(ctx, &fresh, db.Values{
			"plan":                plan,
			"interval":            interval,
			"product_id":          product,
			"previous_plan":       previousPlan,
			"previous_plan_until": previousPlanUntil,
		}); err != nil {
			return err
		}
		*subscription = fresh

		return nil
	})
}

// RemindTrials emails each owner once, two days before the trial ends, while the workspace has no plan.
func RemindTrials(ctx context.Context) error {
	if !Enabled(ctx) || PlansSoon(ctx) {
		return nil
	}
	now := date.Now(ctx)
	workspaces, err := model.Query[models.Workspace]().
		With("billing_subscription").
		WhereNull("trial_reminded_at").
		Where("trial_ends_at", ">", now).
		Where("trial_ends_at", "<=", now.Add(reminder)).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range workspaces {
		if subscription := workspaces[i].BillingSubscription; subscription != nil && subscription.AllowsSending(ctx) {
			continue
		}
		if err := remind(ctx, &workspaces[i]); err != nil {
			return err
		}
	}

	return nil
}

func remind(ctx context.Context, workspace *models.Workspace) error {
	overview, err := urls.Route(ctx, "dashboard.show", "workspace", workspace.Slug)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, workspace, db.Values{"trial_reminded_at": date.Now(ctx)}); err != nil {
			return err
		}

		return notifications.TellOwners(ctx, workspace, notifications.TrialEnding{
			Workspace: workspace.Name,
			EndsOn:    workspace.TrialEndsAt.Format("Jan 2"),
			URL:       overview,
		})
	})
}

// Portal is a link into Creem's customer portal, where the owner changes card, cancels or downloads invoices.
func Portal(ctx context.Context, customerID string) (string, error) {
	response, err := client(ctx).JSON(map[string]string{"customer_id": customerID}).PostJSON[struct {
		URL string `json:"customer_portal_link"`
	}](ctx, "/v1/customers/billing")

	return response.URL, err
}

// Verify says whether signature is Creem's HMAC-SHA256 of the raw body under the webhook secret.
func Verify(ctx context.Context, body []byte, signature string) bool {
	secret := services.From(ctx).Creem.WebhookSecret
	expected, err := hex.DecodeString(signature)
	if secret == "" || err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hmac.Equal(mac.Sum(nil), expected)
}

type event struct {
	ID        string          `json:"id"`
	EventType string          `json:"eventType"`
	CreatedAt int64           `json:"created_at"`
	Object    json.RawMessage `json:"object"`
}

// occurredAt is when Creem says the event happened, or now for an event without a time.
func (e event) occurredAt(ctx context.Context) time.Time {
	if e.CreatedAt == 0 {
		return date.Now(ctx)
	}

	return time.UnixMilli(e.CreatedAt).UTC()
}

type subscription struct {
	ID          string                    `json:"id"`
	Status      models.SubscriptionStatus `json:"status"`
	Product     ref                       `json:"product"`
	Customer    ref                       `json:"customer"`
	PeriodStart *time.Time                `json:"current_period_start_date"`
	PeriodEnd   *time.Time                `json:"current_period_end_date"`
	Metadata    metadata                  `json:"metadata"`
}

type metadata struct {
	WorkspaceID string `json:"workspace_id"`
}

// ref is a Creem object that arrives either expanded or as its id.
type ref string

func (r *ref) UnmarshalJSON(data []byte) error {
	var object struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &object) == nil {
		*r = ref(object.ID)
		return nil
	}

	return json.Unmarshal(data, (*string)(r))
}

var statuses = []models.SubscriptionStatus{
	models.SubscriptionActive, models.SubscriptionTrialing, models.SubscriptionPastDue, models.SubscriptionUnpaid,
	models.SubscriptionPaused, models.SubscriptionScheduledCancel, models.SubscriptionCanceled, models.SubscriptionExpired,
}

// Handle applies one Creem webhook event, once: a redelivery with the same id changes nothing.
func Handle(ctx context.Context, body []byte) error {
	var e event
	if err := json.Unmarshal(body, &e); err != nil || e.ID == "" {
		return err
	}

	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		inserted, err := db.Table("billing_events").InsertOrIgnore(ctx,
			db.Values{"id": e.ID, "event_type": e.EventType, "received_at": date.Now(ctx)})
		if err != nil || inserted == 0 {
			return err
		}

		switch {
		case e.EventType == "checkout.completed":
			var checkout struct {
				Subscription subscription `json:"subscription"`
				Metadata     metadata     `json:"metadata"`
			}
			if err := json.Unmarshal(e.Object, &checkout); err != nil {
				return err
			}
			workspaceMeta := checkout.Subscription.Metadata.WorkspaceID
			if _, err := uuid.Parse(workspaceMeta); err != nil {
				workspaceMeta = checkout.Metadata.WorkspaceID
			}
			workspace, err := lockWorkspaceForEvent(ctx, workspaceMeta, checkout.Subscription.ID)
			if err != nil || workspace == nil {
				return err
			}
			if err := ForgetCheckout(ctx, workspace); err != nil {
				return err
			}
			return syncSubscriptionFromCreem(ctx, workspace.ID, checkout.Subscription, e.occurredAt(ctx))
		case e.EventType == "dispute.created":
			var dispute struct {
				Subscription ref `json:"subscription"`
			}
			if err := json.Unmarshal(e.Object, &dispute); err != nil {
				return err
			}
			return markDisputed(ctx, string(dispute.Subscription), e.occurredAt(ctx))
		case strings.HasPrefix(e.EventType, "subscription."):
			var s subscription
			if err := json.Unmarshal(e.Object, &s); err != nil {
				return err
			}
			workspace, err := lockWorkspaceForEvent(ctx, s.Metadata.WorkspaceID, s.ID)
			if err != nil || workspace == nil {
				return err
			}
			return syncSubscriptionFromCreem(ctx, workspace.ID, s, e.occurredAt(ctx))
		}

		return nil
	})
}

// lockWorkspaceForEvent resolves the event's workspace and locks it before any write to billing_subscriptions.
func lockWorkspaceForEvent(ctx context.Context, workspaceMeta, creemSubID string) (*models.Workspace, error) {
	workspaceID, err := uuid.Parse(workspaceMeta)
	if err != nil {
		if creemSubID == "" {
			return nil, nil
		}
		sub, lookupErr := model.Query[models.BillingSubscription]().WhereEq("creem_subscription_id", creemSubID).First(ctx)
		if db.IsNotFound(lookupErr) {
			return nil, nil
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		workspaceID = sub.WorkspaceID
	}

	workspace, err := model.Query[models.Workspace]().WhereEq("id", workspaceID).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &workspace, nil
}

func markDisputed(ctx context.Context, creemSubID string, occurredAt time.Time) error {
	if creemSubID == "" {
		return nil
	}
	workspace, err := lockWorkspaceForEvent(ctx, "", creemSubID)
	if err != nil || workspace == nil {
		return err
	}
	current, err := model.Query[models.BillingSubscription]().
		WhereEq("workspace_id", workspace.ID).
		LockForUpdate().
		First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.CreemSubscriptionID == nil || *current.CreemSubscriptionID != creemSubID {
		return nil
	}
	if current.LastEventAt != nil && occurredAt.Before(*current.LastEventAt) {
		return nil
	}

	return model.Update(ctx, &current, db.Values{
		"status":        models.SubscriptionDisputed,
		"last_event_at": &occurredAt,
	})
}

// syncSubscriptionFromCreem brings the workspace's subscription row in line with a Creem subscription, unless a newer event already did.
func syncSubscriptionFromCreem(ctx context.Context, workspaceID uuid.UUID, s subscription, occurredAt time.Time) error {
	if s.ID == "" || !slices.Contains(statuses, s.Status) {
		return nil
	}
	plan, interval, known := planOf(ctx, string(s.Product))
	if !known {
		return nil
	}
	current, err := model.Query[models.BillingSubscription]().
		WhereEq("workspace_id", workspaceID).
		LockForUpdate().
		First(ctx)
	if db.IsNotFound(err) {
		current, err = models.BillingSubscription{WorkspaceID: workspaceID}, nil
	}
	if err != nil {
		return err
	}
	if current.LastEventAt != nil && occurredAt.Before(*current.LastEventAt) {
		return nil
	}

	current.LastEventAt = &occurredAt
	current.Status = s.Status
	current.CreemSubscriptionID = &s.ID
	current.PastDueSince = pastDueSince(ctx, s.Status, current.PastDueSince)
	current.ProductID = cmp.Or(string(s.Product), current.ProductID)
	current.PreviousPlan, current.PreviousPlanUntil = current.KeepsUntilPeriodEnd(ctx, plan)
	current.Plan, current.Interval = plan, interval
	if s.Customer != "" {
		customer := string(s.Customer)
		current.CreemCustomerID = &customer
	}
	if s.PeriodStart != nil {
		current.CurrentPeriodStart = s.PeriodStart
	}
	if s.PeriodEnd != nil {
		current.CurrentPeriodEnd = s.PeriodEnd
	}

	if current.ID == uuid.Nil() {
		return model.Create(ctx, &current)
	}

	return model.Save(ctx, &current)
}

func pastDueSince(ctx context.Context, status models.SubscriptionStatus, since *time.Time) *time.Time {
	switch {
	case !status.IsLate():
		return nil
	case since != nil:
		return since
	}
	now := date.Now(ctx)

	return &now
}

// productFor reads the plan and interval's product from CREEM_PRODUCTS.
func productFor(ctx context.Context, plan models.Plan, interval models.Interval) (string, error) {
	name := string(plan) + "_" + string(interval)
	if id := services.From(ctx).Creem.Products[name]; id != "" {
		return id, nil
	}

	return "", fmt.Errorf("CREEM_PRODUCTS has no %s", name)
}

func planOf(ctx context.Context, productID string) (models.Plan, models.Interval, bool) {
	if productID == "" {
		return "", "", false
	}
	products := services.From(ctx).Creem.Products
	for _, plan := range models.Plans {
		for _, interval := range []models.Interval{models.Monthly, models.Yearly} {
			if products[string(plan)+"_"+string(interval)] == productID {
				return plan, interval, true
			}
		}
	}

	return "", "", false
}

func client(ctx context.Context) *httpclient.Client {
	creem := services.From(ctx).Creem

	return httpclient.BaseURL(creem.BaseURL()).Header("x-api-key", creem.APIKey).AcceptJSON().EnsureSuccessful()
}
