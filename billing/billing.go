// Package billing charges for Sesame through Creem: subscriptions, metered sends and what a workspace may send.
package billing

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"

	"app/models"
	"app/services"
)

// Required is why a workspace without a subscription in good standing can't send.
const Required = "This workspace needs an active subscription to send. Its owner can set one up in Settings."

// Summary is what the owner sees on the Billing card, and what Overview flags.
type Summary struct {
	Plan             models.Plan                 `json:"plan"`
	Subscription     *models.BillingSubscription `json:"subscription"`
	CanSend          bool                        `json:"can_send"`
	EmailsThisPeriod *int64                      `json:"emails_this_period"`
	IncludedEmails   int                         `json:"included_emails"`
}

func Enabled(ctx context.Context) bool {
	return services.From(ctx).Creem.Enabled
}

func CanSend(ctx context.Context, workspace *models.Workspace) (bool, error) {
	if !Enabled(ctx) {
		return true, nil
	}
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)

	return subscription != nil && subscription.AllowsSending(ctx), err
}

// Admit runs inside the admission transaction: a workspace sends only on a subscription in good standing, and a
// managed workspace's sends are counted for its plan. sends is 0 for test sends, which don't count. It returns why
// the send is refused, or "".
func Admit(ctx context.Context, workspace *models.Workspace, reference uuid.UUID, sends int) (string, error) {
	allowed, err := CanSend(ctx, workspace)
	if err != nil || !allowed {
		return Required, err
	}
	if !Enabled(ctx) || workspace.Mode != models.Tenant || sends == 0 {
		return "", nil
	}

	_, err = db.Exec(ctx, `
		insert into usage_records (id, workspace_id, reference, emails, created_at) values (?, ?, ?, ?, ?)
		on conflict (reference) do nothing`,
		uuid.NewV7(), workspace.ID, reference, sends, date.Now(ctx))

	return "", err
}

// Release uncounts a send that never left, unless it was already reported.
func Release(ctx context.Context, reference uuid.UUID) error {
	_, err := db.Exec(ctx, "delete from usage_records where reference = ? and report_id is null", reference)

	return err
}

func SummaryOf(ctx context.Context, workspace *models.Workspace) (*Summary, error) {
	if !Enabled(ctx) {
		return nil, nil
	}
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}
	summary := Summary{
		Plan:           planOf(workspace),
		Subscription:   subscription,
		CanSend:        subscription != nil && subscription.AllowsSending(ctx),
		IncludedEmails: services.From(ctx).Creem.IncludedEmails,
	}
	if subscription != nil && summary.Plan == models.PlanManaged {
		since := time.Time{}
		if subscription.CurrentPeriodStart != nil {
			since = *subscription.CurrentPeriodStart
		}
		emails, err := db.SelectOne[int64](ctx, `
			select coalesce(sum(emails), 0)::bigint from usage_records where workspace_id = ? and created_at >= ?`,
			workspace.ID, since)
		if err != nil {
			return nil, err
		}
		summary.EmailsThisPeriod = &emails
	}

	return &summary, nil
}

// Checkout starts a Creem checkout for the workspace's plan and returns where to send its owner.
func Checkout(ctx context.Context, workspace *models.Workspace, owner *models.User, successURL string) (string, error) {
	creem := services.From(ctx).Creem
	product := creem.OwnAWSProduct
	if planOf(workspace) == models.PlanManaged {
		product = creem.ManagedProduct
	}
	if product == "" {
		return "", errors.New("set CREEM_PRODUCT_OWN_AWS and CREEM_PRODUCT_MANAGED to sell plans")
	}

	response, err := client(ctx).JSON(map[string]any{
		"product_id":  product,
		"request_id":  str.UUID7(),
		"customer":    map[string]string{"email": owner.Email},
		"success_url": successURL,
		"metadata":    map[string]any{"workspace_id": workspace.ID},
	}).PostJSON[struct {
		URL string `json:"checkout_url"`
	}](ctx, "/v1/checkouts")

	return response.URL, err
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
	Object    json.RawMessage `json:"object"`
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

	return db.Transaction(ctx, func(ctx context.Context) error {
		inserted, err := db.Exec(ctx, `
			insert into billing_events (id, event_type, received_at) values (?, ?, ?) on conflict (id) do nothing`,
			e.ID, e.EventType, date.Now(ctx))
		if err != nil {
			return err
		}
		if fresh, err := inserted.RowsAffected(); err != nil || fresh == 0 {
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
			if checkout.Subscription.Metadata.WorkspaceID == "" {
				checkout.Subscription.Metadata = checkout.Metadata
			}
			return sync(ctx, checkout.Subscription)
		case e.EventType == "dispute.created":
			var dispute struct {
				Subscription ref `json:"subscription"`
			}
			if err := json.Unmarshal(e.Object, &dispute); err != nil {
				return err
			}
			_, err := db.Exec(ctx, "update billing_subscriptions set status = ?, updated_at = ? where creem_subscription_id = ?",
				models.SubscriptionDisputed, date.Now(ctx), string(dispute.Subscription))
			return err
		case strings.HasPrefix(e.EventType, "subscription."):
			var s subscription
			if err := json.Unmarshal(e.Object, &s); err != nil {
				return err
			}
			return sync(ctx, s)
		}

		return nil
	})
}

// sync brings the workspace's subscription row in line with a Creem subscription.
func sync(ctx context.Context, s subscription) error {
	if s.ID == "" || !slices.Contains(statuses, s.Status) {
		return nil
	}
	current, err := model.Query[models.BillingSubscription]().WhereEq("creem_subscription_id", s.ID).First(ctx)
	if db.IsNotFound(err) {
		workspaceID, parseErr := uuid.Parse(s.Metadata.WorkspaceID)
		if parseErr != nil {
			return nil
		}
		current, err = model.Query[models.BillingSubscription]().WhereEq("workspace_id", workspaceID).First(ctx)
		if db.IsNotFound(err) {
			exists, lookupErr := model.Query[models.Workspace]().WhereEq("id", workspaceID).Exists(ctx)
			if lookupErr != nil || !exists {
				return lookupErr
			}
			current, err = models.BillingSubscription{WorkspaceID: workspaceID}, nil
		}
	}
	if err != nil {
		return err
	}

	current.Status = s.Status
	current.CreemSubscriptionID = &s.ID
	current.PastDueSince = pastDueSince(ctx, s.Status, current.PastDueSince)
	current.ProductID = cmp.Or(string(s.Product), current.ProductID)
	current.Plan = models.PlanOwnAWS
	if current.ProductID == services.From(ctx).Creem.ManagedProduct {
		current.Plan = models.PlanManaged
	}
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

// ReportUsage reports counted sends to the Creem meter. Each batch keeps its id across retries, and Creem records an
// event id once, so a retry after a timeout can't bill twice.
func ReportUsage(ctx context.Context) error {
	if !Enabled(ctx) {
		return nil
	}
	_, err := db.Exec(ctx, `
		update usage_records set report_id = batches.id
		from (select distinct workspace_id, gen_random_uuid() as id from usage_records where report_id is null) batches
		where usage_records.workspace_id = batches.workspace_id and usage_records.report_id is null`)
	if err != nil {
		return err
	}
	type batch struct {
		ReportID   uuid.UUID `json:"report_id"`
		CustomerID string    `json:"customer_id"`
		Emails     int64     `json:"emails"`
		LastAt     time.Time `json:"last_at"`
	}
	batches, err := db.Select[batch](ctx, `
		select usage_records.report_id, billing_subscriptions.creem_customer_id as customer_id,
		       sum(usage_records.emails)::bigint as emails, max(usage_records.created_at) as last_at
		from usage_records
		join billing_subscriptions on billing_subscriptions.workspace_id = usage_records.workspace_id
		where usage_records.reported_at is null and usage_records.report_id is not null
		  and billing_subscriptions.creem_customer_id is not null
		group by 1, 2`)
	if err != nil {
		return err
	}

	meter := services.From(ctx).Creem.MeterEvent
	for chunk := range slices.Chunk(batches, 100) {
		events := make([]map[string]any, len(chunk))
		reported := make([]uuid.UUID, len(chunk))
		for i, b := range chunk {
			events[i] = map[string]any{
				"name":        meter,
				"customer_id": b.CustomerID,
				"event_id":    b.ReportID,
				"timestamp":   b.LastAt,
				"properties":  map[string]int64{"emails": b.Emails},
			}
			reported[i] = b.ReportID
		}
		if _, err := client(ctx).JSON(map[string]any{"events": events}).Post(ctx, "/v1/events/ingest"); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "update usage_records set reported_at = ? where report_id in (?)", date.Now(ctx), db.In(reported))
		if err != nil {
			return err
		}
	}

	return nil
}

func planOf(workspace *models.Workspace) models.Plan {
	if workspace.Mode == models.Tenant {
		return models.PlanManaged
	}

	return models.PlanOwnAWS
}

func client(ctx context.Context) *httpclient.Client {
	creem := services.From(ctx).Creem

	return httpclient.BaseURL(creem.BaseURL()).Header("x-api-key", creem.APIKey).AcceptJSON().EnsureSuccessful()
}
