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
	Plan         models.Plan                 `json:"plan"`
	Subscription *models.BillingSubscription `json:"subscription"`
	CanSend      bool                        `json:"can_send"`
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

func SummaryOf(ctx context.Context, workspace *models.Workspace) (*Summary, error) {
	if !Enabled(ctx) {
		return nil, nil
	}
	subscription, err := models.SubscriptionOf(ctx, workspace.ID)
	if err != nil {
		return nil, err
	}

	return &Summary{
		Plan:         models.PlanOwnAWS,
		Subscription: subscription,
		CanSend:      subscription != nil && subscription.AllowsSending(ctx),
	}, nil
}

// Checkout starts a Creem checkout for the workspace's plan and returns where to send its owner.
func Checkout(ctx context.Context, workspace *models.Workspace, owner *models.User, successURL string) (string, error) {
	product := services.From(ctx).Creem.OwnAWSProduct
	if product == "" {
		return "", errors.New("set CREEM_PRODUCT_OWN_AWS to sell the plan")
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

func client(ctx context.Context) *httpclient.Client {
	creem := services.From(ctx).Creem

	return httpclient.BaseURL(creem.BaseURL()).Header("x-api-key", creem.APIKey).AcceptJSON().EnsureSuccessful()
}
