package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/jobs"
	"app/models"
	"app/services"
	"app/services/aws"
	"app/services/dns"
)

// SendError is a send Sesame refuses, named by Code after the gate that refused it.
type SendError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *SendError) Error() string   { return e.Message }
func (e *SendError) StatusCode() int { return e.Status }

func refuse(status int, code, message string) *SendError {
	return &SendError{Status: status, Code: code, Message: message, Details: map[string]any{}}
}

var ErrScope = refuse(http.StatusForbidden, "scope", "This key doesn't allow that. Check its access on the API keys page.")

func invalidSend(message string) *SendError {
	return refuse(http.StatusUnprocessableEntity, "validation", message)
}

type Outgoing struct {
	Payload   models.Payload
	Region    string
	ClientRef *string
}

// Origin is who asked for a send: an API key, a member's test send from the app, or Sesame itself.
type Origin struct {
	Source models.Source
	Key    *models.ApiKey
}

var (
	TestSend   = Origin{Source: models.FromTest}
	SystemSend = Origin{Source: models.FromSystem}
)

func KeySend(key *models.ApiKey) Origin {
	return Origin{Source: models.FromAPI, Key: key}
}

// Admit runs every admission gate and, if all pass, stores the message and its content in one transaction. created is
// false when an idempotency key replayed an earlier send.
func Admit(ctx context.Context, workspace *models.Workspace, origin Origin, outgoing Outgoing, idempotencyKey string) (message models.Message, created bool, err error) {
	source, keyID := origin.Source, (*uuid.UUID)(nil)
	if key := origin.Key; key != nil {
		if err := Require(key, models.SendScope); err != nil {
			return message, false, err
		}
		keyID = &key.ID
	}
	request, err := json.Marshal([]any{outgoing.Payload, outgoing.Region})
	if err != nil {
		return message, false, err
	}
	requestDigest := models.HashToken(string(request))
	var keyDigest *string
	if idempotencyKey != "" {
		keyDigest = new(models.HashToken(idempotencyKey))
	}

	if existing, found, err := replayed(ctx, workspace, keyDigest, requestDigest); found || err != nil {
		return existing, false, err
	}
	if workspace.SendingStatus == models.Suspended {
		return message, false, refuse(http.StatusForbidden, "workspace_suspended", "This workspace is suspended.")
	}

	payload := outgoing.Payload
	if err := validate(ctx, payload, request); err != nil {
		return message, false, err
	}
	from, err := addressOf(payload.From)
	if err != nil {
		return message, false, err
	}
	identity, err := sender(ctx, workspace, from, outgoing.Region)
	if err != nil {
		return message, false, err
	}
	workspaceRegion, err := model.Find[models.WorkspaceRegion](ctx, identity.WorkspaceRegionID)
	if err != nil {
		return message, false, err
	}
	connectionRegion, err := model.Find[models.ConnectionRegion](ctx, workspaceRegion.ConnectionRegionID)
	if err != nil {
		return message, false, err
	}
	recipients := payload.Recipients()
	if err := usable(&workspaceRegion, &connectionRegion); err != nil {
		return message, false, err
	}
	if err := sandbox(ctx, &connectionRegion, recipients); err != nil {
		return message, false, err
	}
	if err := quota(ctx, &workspaceRegion, &connectionRegion, len(recipients)); err != nil {
		return message, false, err
	}
	if err := suppressed(ctx, workspace, recipients); err != nil {
		return message, false, err
	}

	message = models.Message{
		WorkspaceID:          workspace.ID,
		WorkspaceRegionID:    workspaceRegion.ID,
		IdentityID:           &identity.ID,
		Region:               workspaceRegion.Region,
		Source:               source,
		ApiKeyID:             keyID,
		IdempotencyKeyDigest: keyDigest,
		RequestDigest:        requestDigest,
		FromAddress:          from,
		ToCount:              int32(len(payload.To)),
		CcCount:              int32(len(payload.Cc)),
		BccCount:             int32(len(payload.Bcc)),
		RecipientsPreview:    preview(recipients),
		ClientRef:            outgoing.ClientRef,
		State:                models.Queued,
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &message); err != nil {
			return err
		}
		denial, err := services.From(ctx).Billing.Admit(ctx, workspace.ID, message.ID, len(recipients))
		if err != nil {
			return err
		}
		if denial != nil {
			return refuse(http.StatusPaymentRequired, denial.Code, denial.Message)
		}

		ttl, err := models.Policy[int](ctx, "send.payload_ttl_seconds")
		if err != nil {
			return err
		}
		content := models.TransientPayload{ID: message.ID, ExpiresAt: date.Now(ctx).Add(time.Duration(ttl) * time.Second)}
		content.Content.Value = payload
		if err := model.Create(ctx, &content); err != nil {
			return err
		}
		if err := countAccepted(ctx, &message, len(recipients)); err != nil {
			return err
		}
		_, err = queue.Dispatch(ctx, jobs.SendMessage{MessageID: message.ID})

		return err
	})
	if err == nil {
		return message, true, nil
	}

	// A concurrent request with the same key won the insert, so answer as it did.
	if existing, found, _ := replayed(ctx, workspace, keyDigest, requestDigest); found {
		return existing, false, nil
	}

	return message, false, err
}

func replayed(ctx context.Context, workspace *models.Workspace, keyDigest *string, requestDigest string) (models.Message, bool, error) {
	if keyDigest == nil {
		return models.Message{}, false, nil
	}
	existing, err := model.Related[models.Message](workspace, "messages").WhereEq("idempotency_key_digest", *keyDigest).First(ctx)
	switch {
	case db.IsNotFound(err):
		return existing, false, nil
	case err != nil:
		return existing, false, err
	case existing.RequestDigest != requestDigest:
		return existing, false, refuse(http.StatusConflict, "idempotency_conflict", "This idempotency key was already used for a different request.")
	}

	return existing, true, nil
}

func validate(ctx context.Context, payload models.Payload, request []byte) error {
	if payload.HTML == nil && payload.Text == nil {
		return invalidSend("Add an html or text body.")
	}

	maxRecipients, err := models.Policy[int](ctx, "send.max_recipients")
	if err != nil {
		return err
	}
	if len(payload.Recipients()) > maxRecipients {
		return invalidSend(fmt.Sprintf("A send can have at most %d recipients.", maxRecipients))
	}

	maxBytes, err := models.Policy[int](ctx, "send.max_bytes")
	if err != nil {
		return err
	}
	if len(request) > maxBytes {
		return invalidSend(fmt.Sprintf("A send can be at most %d bytes.", maxBytes))
	}

	return nil
}

func sender(ctx context.Context, workspace *models.Workspace, from, region string) (models.Identity, error) {
	identities, err := model.Related[models.Identity](workspace, "identities").
		Scope(models.SendsAs(from)).
		When(region != "", func(q *model.Builder[models.Identity]) *model.Builder[models.Identity] {
			return q.WhereEq("region", region)
		}).
		Get(ctx)
	if err != nil {
		return models.Identity{}, err
	}
	if len(identities) == 0 {
		message := from + " isn't a verified sender of this workspace."
		if region != "" {
			message = from + " isn't a verified sender in " + region + "."
		}
		return models.Identity{}, refuse(http.StatusUnprocessableEntity, "sender", message)
	}

	home := slices.IndexFunc(identities, func(i models.Identity) bool { return i.Region == workspace.HomeRegion })

	return identities[max(home, 0)], nil
}

func usable(workspaceRegion *models.WorkspaceRegion, connectionRegion *models.ConnectionRegion) error {
	var reason string
	switch {
	case workspaceRegion.Status != models.WorkspaceRegionActive:
		reason = "isn't set up for this workspace yet"
	case !slices.Contains([]models.RegionStatus{models.RegionSandbox, models.RegionReview, models.RegionProduction}, connectionRegion.Status),
		connectionRegion.WiringStatus != models.WiringReady:
		reason = "isn't ready to send yet"
	case connectionRegion.EnforcementStatus != nil && *connectionRegion.EnforcementStatus == "SHUTDOWN",
		!connectionRegion.SendingEnabled,
		workspaceRegion.SesTenantAwsStatus != nil && *workspaceRegion.SesTenantAwsStatus == aws.SendingDisabled:
		reason = "has sending turned off by AWS"
	default:
		return nil
	}

	return refuse(http.StatusConflict, "region", workspaceRegion.Region+" "+reason+".")
}

func sandbox(ctx context.Context, connectionRegion *models.ConnectionRegion, recipients []string) error {
	if connectionRegion.Status == models.RegionProduction {
		return nil
	}

	verified, err := model.Query[models.Identity]().
		WhereEq("aws_connection_id", connectionRegion.AwsConnectionID).
		WhereEq("region", connectionRegion.Region).
		WhereEq("status", models.IdentityVerified).
		Get(ctx)
	if err != nil {
		return err
	}
	allowed := func(recipient string) bool {
		domain := dns.DomainOf(recipient)
		return domain == models.SimulatorDomain || slices.ContainsFunc(verified, func(i models.Identity) bool {
			return i.Kind == models.EmailIdentity && i.Name == recipient || i.Kind == models.DomainIdentity && i.Name == domain
		})
	}

	var refused []string
	for _, recipient := range recipients {
		if !allowed(recipient) {
			refused = append(refused, recipient)
		}
	}
	if len(refused) == 0 {
		return nil
	}

	sandboxed := refuse(http.StatusUnprocessableEntity, "sandbox", "This region is in the SES sandbox, so it can only send to verified addresses.")
	sandboxed.Details["recipients"] = refused

	return sandboxed
}

func quota(ctx context.Context, workspaceRegion *models.WorkspaceRegion, connectionRegion *models.ConnectionRegion, sends int) error {
	over := refuse(http.StatusTooManyRequests, "quota", "This would go over the region's 24-hour sending quota.")
	if connectionRegion.Sent24h+float64(sends) > connectionRegion.Max24h {
		return over
	}
	if workspaceRegion.DailyQuota == nil {
		return nil
	}

	sent, err := workspaceRegion.Sent24h(ctx)
	if err != nil {
		return err
	}
	if sent+int64(sends) > int64(*workspaceRegion.DailyQuota) {
		return over
	}

	return nil
}

func suppressed(ctx context.Context, workspace *models.Workspace, recipients []string) error {
	found, err := model.Related[models.Suppression](workspace, "suppressions").WhereIn("email", recipients).Pluck[string](ctx, "email")
	if err != nil || len(found) == 0 {
		return err
	}

	refused := refuse(http.StatusUnprocessableEntity, "suppression", "Some recipients are on the suppression list.")
	refused.Details["suppressed"] = found

	return refused
}

func countAccepted(ctx context.Context, message *models.Message, sends int) error {
	_, err := db.Exec(ctx, `
		insert into usage_daily (workspace_id, region, day, metric, count) values (?, ?, ?, 'accepted', ?)
		on conflict (workspace_id, region, day, metric) do update set count = usage_daily.count + excluded.count`,
		message.WorkspaceID, message.Region, date.Of(date.Now(ctx)), sends)

	return err
}

// addressOf is the bare address of a From value such as `Acme <hello@acme.io>`.
func addressOf(from string) (string, error) {
	address := from
	if i := strings.LastIndex(from, "<"); i >= 0 {
		address = strings.TrimSuffix(from[i+1:], ">")
	}
	address = strings.ToLower(strings.TrimSpace(address))

	local, domain, found := strings.Cut(address, "@")
	if !found || local == "" || !strings.Contains(domain, ".") || strings.Contains(address, " ") {
		return "", invalidSend(from + " isn't a valid From address.")
	}

	return address, nil
}

func preview(recipients []string) string {
	switch len(recipients) {
	case 0:
		return ""
	case 1:
		return recipients[0]
	}

	return fmt.Sprintf("%s and %d more", recipients[0], len(recipients)-1)
}

// Require refuses a key that doesn't allow scope.
func Require(key *models.ApiKey, scope models.Scope) error {
	if !key.Can(scope) {
		return ErrScope
	}

	return nil
}
