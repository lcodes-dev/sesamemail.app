package actions

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/billing"
	"app/dns"
	"app/models"
	"app/services"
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

func invalidSend(message string) *SendError {
	return refuse(http.StatusUnprocessableEntity, "validation", message)
}

type Outgoing struct {
	Payload   models.Payload
	Region    string
	ClientRef *string
	// SendAt is when to send it, or nil for right away.
	SendAt *time.Time
	// Relayed is what an app that speaks Mailgun's API recognises the email by.
	Relayed *models.Relayed
}

// Origin is who asked for a send: an API key, a member's test send from the app, Sesame itself, or an inbox reply.
type Origin struct {
	Source models.Source
	Key    *models.ApiKey
}

var (
	TestSend       = Origin{Source: models.FromTest}
	SystemSend     = Origin{Source: models.FromSystem}
	InboxSend      = Origin{Source: models.FromInbox}
	AutomationSend = Origin{Source: models.FromAutomation}
)

func KeySend(key *models.ApiKey) Origin {
	return Origin{Source: models.FromAPI, Key: key}
}

// Admission is a sender cleared to send: its identity, its region and the workspace's billing, checked once. A
// campaign opens one per tick and sends each recipient's email through it.
type Admission struct {
	workspace *models.Workspace
	identity  models.Identity
	region    models.ConnectionRegion
	from      string
	interval  time.Duration

	sandboxChecked    bool
	sandboxIdentities []models.Identity
}

// OpenAdmission checks what every email from one address shares: the address is a verified sender, its region can
// send, and the workspace's billing allows sending.
func OpenAdmission(ctx context.Context, workspace *models.Workspace, from, region string) (*Admission, error) {
	identity, err := findSendingIdentity(ctx, workspace, from, region)
	if err != nil {
		return nil, err
	}
	connectionRegion, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil {
		return nil, err
	}
	if err := checkRegionCanSend(&connectionRegion); err != nil {
		return nil, err
	}
	gate, err := billing.GateOf(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if !gate.CanSend() {
		return nil, refuse(http.StatusPaymentRequired, "billing_required", billing.Required)
	}
	interval, err := connectionRegion.SendInterval(ctx)
	if err != nil {
		return nil, err
	}

	return &Admission{workspace: workspace, identity: identity, region: connectionRegion, from: from, interval: interval}, nil
}

// Identity is the verified identity the sender sends as.
func (a *Admission) Identity() *models.Identity { return &a.identity }

// Region is the region the sender sends from.
func (a *Admission) Region() *models.ConnectionRegion { return &a.region }

// ReserveSlots books n consecutive send slots in the region, returning the first slot and spacing between slots.
func (a *Admission) ReserveSlots(ctx context.Context, n int) (time.Time, time.Duration, error) {
	first, err := a.region.ReserveSendSlots(ctx, n, a.interval)

	return first, a.interval, err
}

// Message is one email to admit through an open admission.
type Message struct {
	Origin              Origin
	Payload             models.Payload
	ClientRef           *string
	KeyDigest           *string
	RequestDigest       string
	CampaignRecipientID *uuid.UUID
	ContactID           *uuid.UUID
	Relayed             *models.Relayed
	// SendAt is a slot the caller reserved.
	SendAt *time.Time
	// Scheduled is when the sender wants it to go out, which has no slot yet.
	Scheduled            *time.Time
	SkipSuppressionCheck bool
}

// Send runs the checks of one email (sandbox, suppressions, quota), gives it a send slot, and stores it with its
// content and its job in one transaction so a failure never leaks quota or a slot.
func (a *Admission) Send(ctx context.Context, email Message) (models.Message, error) {
	payload := email.Payload
	recipients := payload.Recipients()
	if err := a.checkSandboxAllowsRecipients(ctx, recipients); err != nil {
		return models.Message{}, err
	}
	if !email.SkipSuppressionCheck {
		if err := checkNoSuppressedRecipients(ctx, a.workspace, recipients); err != nil {
			return models.Message{}, err
		}
	}

	var message models.Message
	prevSent24h := a.region.Sent24h
	err := db.Transaction(ctx, func(ctx context.Context) error {
		scheduled := email.Scheduled != nil
		var slot time.Time
		if at := cmp.Or(email.Scheduled, email.SendAt); at != nil {
			slot = *at
		}
		if !scheduled {
			if err := countTowardQuota(ctx, &a.region, len(recipients)); err != nil {
				return err
			}
		}
		if slot.IsZero() {
			var err error
			slot, err = a.region.ReserveSendSlots(ctx, 1, a.interval)
			if err != nil {
				return err
			}
		}

		message = a.messageFor(ctx, email, slot)
		if scheduled {
			message.State = models.Scheduled
		}
		if err := model.Create(ctx, &message); err != nil {
			return err
		}
		ttl, err := models.Policy[int](ctx, models.PolicySendPayloadTTLSeconds)
		if err != nil {
			return err
		}
		content := models.TransientPayload{ID: message.ID, ExpiresAt: latest(date.Now(ctx), slot).Add(time.Duration(ttl) * time.Second)}
		content.Content.Value = payload
		if err := model.Create(ctx, &content); err != nil {
			return err
		}
		if err := models.CountUsage(ctx, message.WorkspaceID, message.Region, models.UsageAccepted, len(recipients)); err != nil {
			return err
		}
		if scheduled {
			_, err = queue.DelayUntil(slot).Dispatch(ctx, ReleaseScheduled{MessageID: message.ID})
			return err
		}
		_, err = queue.DelayUntil(slot).Dispatch(ctx, services.From(ctx).SendMessageJob(message.ID))

		return err
	})
	if err != nil {
		a.region.Sent24h = prevSent24h
	}

	return message, err
}

// messageFor is the queued messages row for the email, to be sent at slot.
func (a *Admission) messageFor(ctx context.Context, email Message, slot time.Time) models.Message {
	payload := email.Payload
	recipients := payload.Recipients()
	var keyID *uuid.UUID
	if key := email.Origin.Key; key != nil {
		keyID = &key.ID
	}

	var relayed *db.JSON[models.Relayed]
	if email.Relayed != nil {
		relayed = new(db.NewJSON(*email.Relayed))
	}

	return models.Message{
		Relayed:              relayed,
		WorkspaceID:          a.workspace.ID,
		ConnectionRegionID:   a.region.ID,
		IdentityID:           &a.identity.ID,
		Region:               a.region.Region,
		Source:               email.Origin.Source,
		ApiKeyID:             keyID,
		IdempotencyKeyDigest: email.KeyDigest,
		RequestDigest:        email.RequestDigest,
		FromAddress:          a.from,
		ToCount:              int32(len(payload.To)),
		CcCount:              int32(len(payload.Cc)),
		BccCount:             int32(len(payload.Bcc)),
		RecipientsPreview:    preview(recipients),
		ClientRef:            email.ClientRef,
		State:                models.Queued,
		DispatchedAt:         new(date.Now(ctx)),
		SendAfter:            &slot,
		CampaignRecipientID:  email.CampaignRecipientID,
		ContactID:            email.ContactID,
	}
}

// Admit runs every admission gate for one email and, if all pass, stores the message and its content. created is
// false when an idempotency key replayed an earlier send.
func Admit(ctx context.Context, workspace *models.Workspace, origin Origin, outgoing Outgoing, idempotencyKey string) (message models.Message, created bool, err error) {
	asked := []any{outgoing.Payload, outgoing.Region}
	if outgoing.SendAt != nil {
		asked = append(asked, outgoing.SendAt.UTC())
	}
	request, err := json.Marshal(asked)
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
	if err := validate(ctx, outgoing.Payload, request); err != nil {
		return message, false, err
	}
	scheduled, err := scheduledFor(ctx, outgoing.SendAt)
	if err != nil {
		return message, false, err
	}
	from, err := bareEmailAddress(outgoing.Payload.From)
	if err != nil {
		return message, false, err
	}
	admission, err := OpenAdmission(ctx, workspace, from, outgoing.Region)
	if err != nil {
		return message, false, err
	}
	message, err = admission.Send(ctx, Message{
		Origin: origin, Payload: outgoing.Payload, ClientRef: outgoing.ClientRef, KeyDigest: keyDigest, RequestDigest: requestDigest,
		Scheduled: scheduled, Relayed: outgoing.Relayed,
	})
	if err == nil {
		return message, true, nil
	}

	// A concurrent request with the same key won the insert, so answer as it did.
	if db.IsUniqueViolation(err) {
		if existing, found, replayErr := replayed(ctx, workspace, keyDigest, requestDigest); found || replayErr != nil {
			return existing, false, replayErr
		}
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

	maxRecipients, err := models.Policy[int](ctx, models.PolicySendMaxRecipients)
	if err != nil {
		return err
	}
	if len(payload.Recipients()) > maxRecipients {
		return invalidSend(fmt.Sprintf("A send can have at most %d recipients.", maxRecipients))
	}

	maxBytes, err := models.Policy[int](ctx, models.PolicySendMaxBytes)
	if err != nil {
		return err
	}
	if len(request) > maxBytes {
		return invalidSend(fmt.Sprintf("A send can be at most %d bytes.", maxBytes))
	}

	return nil
}

func findSendingIdentity(ctx context.Context, workspace *models.Workspace, from, region string) (models.Identity, error) {
	identities, err := model.Related[models.Identity](workspace, "identities").
		Scope(models.SendsAs(from)).
		WhereEqIf(region != "", "region", region).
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

func checkRegionCanSend(connectionRegion *models.ConnectionRegion) error {
	var reason string
	switch {
	case !slices.Contains([]models.RegionStatus{models.RegionSandbox, models.RegionReview, models.RegionProduction}, connectionRegion.Status),
		connectionRegion.WiringStatus != models.WiringReady:
		reason = "isn't ready to send yet"
	case connectionRegion.EnforcementStatus != nil && *connectionRegion.EnforcementStatus == "SHUTDOWN",
		!connectionRegion.SendingEnabled:
		reason = "has sending turned off by AWS"
	default:
		return nil
	}

	return refuse(http.StatusConflict, "region", connectionRegion.Region+" "+reason+".")
}

func (a *Admission) checkSandboxAllowsRecipients(ctx context.Context, recipients []string) error {
	if a.region.Status == models.RegionProduction {
		return nil
	}

	if !a.sandboxChecked {
		verified, err := model.Query[models.Identity]().
			WhereEq("aws_connection_id", a.region.AwsConnectionID).
			WhereEq("region", a.region.Region).
			WhereEq("status", models.IdentityVerified).
			Get(ctx)
		if err != nil {
			return err
		}
		a.sandboxIdentities = verified
		a.sandboxChecked = true
	}
	allowed := func(recipient string) bool {
		domain := dns.DomainOf(recipient)
		return domain == models.SimulatorDomain || slices.ContainsFunc(a.sandboxIdentities, func(i models.Identity) bool {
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

// countTowardQuota counts the sends against the region's 24-hour quota at once, so a burst between two quota
// refreshes can't run past it.
func countTowardQuota(ctx context.Context, connectionRegion *models.ConnectionRegion, sends int) error {
	counted, err := connectionRegion.CountTowardQuota(ctx, sends)
	switch {
	case err != nil:
		return err
	case counted:
		return nil
	case connectionRegion.Blocked(date.Now(ctx)):
		return refuse(http.StatusTooManyRequests, "quota", "SES stopped taking this region's email for now. Try again after "+
			connectionRegion.BlockedUntil.UTC().Format("15:04")+" UTC.")
	}

	return refuse(http.StatusTooManyRequests, "quota", "This would go over the region's 24-hour sending quota.")
}

func checkNoSuppressedRecipients(ctx context.Context, workspace *models.Workspace, recipients []string) error {
	found, err := model.Related[models.Suppression](workspace, "suppressions").WhereIn("email", recipients).Pluck[string](ctx, "email")
	if err != nil || len(found) == 0 {
		return err
	}

	refused := refuse(http.StatusUnprocessableEntity, "suppression", "Some recipients are on the suppression list.")
	refused.Details["suppressed"] = found

	return refused
}

// bareEmailAddress is the bare address of a From value such as `Acme <hello@acme.io>`.
func bareEmailAddress(from string) (string, error) {
	parsed, err := mail.ParseAddress(from)
	if err != nil {
		return "", invalidSend(from + " isn't a valid From address.")
	}
	address := strings.ToLower(strings.TrimSpace(parsed.Address))
	local, domain, found := strings.Cut(address, "@")
	if !found || local == "" || !strings.Contains(domain, ".") || strings.ContainsAny(address, " \t\r\n") {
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

// SendTestEmail admits a test email from identity to recipient, returning why it was refused or "" once accepted.
// Without a from address it sends as the identity's own test address.
func SendTestEmail(ctx context.Context, workspace *models.Workspace, identity *models.Identity, from, to, subject string, html, text *string) (string, error) {
	if from == "" {
		from = identity.Name
		if identity.Kind == models.DomainIdentity {
			from = "test@" + identity.Name
		}
	}
	outgoing := Outgoing{
		Payload: models.Payload{
			From:    from,
			To:      []string{to},
			Subject: subject,
			HTML:    html,
			Text:    text,
		},
		Region: identity.Region,
	}
	if _, _, err := Admit(ctx, workspace, TestSend, outgoing, ""); err != nil {
		if refused, ok := errors.AsType[*SendError](err); ok {
			return refused.Message, nil
		}
		return "", err
	}

	return "", nil
}
