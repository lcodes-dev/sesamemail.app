// Package campaigns feeds sending campaigns to the send pipeline at their configured rate, keeping warm-up caps and
// bounce/complaint health limits.
package campaigns

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"uuid"

	"app/actions"
	"app/audience"
	"app/billing"
	"app/dns"
	"app/events"
	"app/models"
	"app/notifications"
)

// regionBacklogLimit is how far ahead a region's send slots may be booked before campaigns stop feeding it, so
// transactional mail sent meanwhile isn't stuck behind a whole campaign.
const regionBacklogLimit = 5 * time.Second

// feeding is everything a campaign's emails share, loaded once per tick.
type feeding struct {
	campaign  models.Campaign
	workspace models.Workspace
	list      models.ContactList
	compiled  *actions.CompiledTemplate
	// relayed are the emails another app wrote for this campaign.
	relayed map[uuid.UUID]models.RelayedContent
	// versions are the subject lines being compared, compiled, by variant.
	versions  map[uuid.UUID]*actions.CompiledTemplate
	admission *actions.Admission
	replyTo   []string
}

// Feed is one tick: each sending campaign hands the recipients its rate allows since the last tick to the send
// pipeline, as messages like any other email, then finishes if nothing is left.
func Feed(ctx context.Context) error {
	campaigns, err := model.Query[models.Campaign]().WhereEq("status", models.CampaignSending).OrderBy("started_at").Get(ctx)
	if err != nil {
		return err
	}

	for i := range campaigns {
		if err := feedOne(ctx, &campaigns[i]); err != nil {
			return err
		}
	}

	return nil
}

func feedOne(ctx context.Context, campaign *models.Campaign) error {
	if err := giveUpStale(ctx, campaign.ID); err != nil {
		return err
	}
	feeding, err := loadCampaignFeeding(ctx, campaign)
	if err != nil {
		return err
	}
	if feeding != nil {
		if err := feedDue(ctx, feeding); err != nil {
			return err
		}
	}

	return models.FinishCampaignIfDone(ctx, campaign.ID)
}

// loadCampaignFeeding loads what the campaign's emails share, or pauses the campaign and returns nil when it can't send.
func loadCampaignFeeding(ctx context.Context, campaign *models.Campaign) (*feeding, error) {
	workspace, err := model.Find[models.Workspace](ctx, campaign.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if workspace.SendingStatus == models.Paused {
		return nil, pause(ctx, &workspace, campaign, "the workspace can't send right now")
	}
	if stop, err := stopReason(ctx, &workspace); err != nil || stop != "" {
		return nil, errors.Join(err, pause(ctx, &workspace, campaign, stop))
	}
	admission, err := actions.OpenAdmission(ctx, &workspace, campaign.FromAddress, campaign.Region)
	if refused, ok := errors.AsType[*actions.SendError](err); ok {
		return nil, pause(ctx, &workspace, campaign, refused.Message)
	} else if err != nil {
		return nil, err
	}
	if admission.Region().MktgConfigSet == nil {
		return nil, pause(ctx, &workspace, campaign, "the sending region isn't ready")
	}
	if stop, err := campaignStopReason(ctx, campaign); err != nil || stop != "" {
		if err != nil {
			return nil, err
		}
		if err := model.Update(ctx, campaign, db.Values{"health_stop": models.HealthStopped}); err != nil {
			return nil, err
		}
		return nil, pause(ctx, &workspace, campaign, stop)
	}
	if campaign.Relayed() {
		relayed, err := relayedEmails(ctx, campaign)

		return &feeding{campaign: *campaign, workspace: workspace, admission: admission, relayed: relayed}, err
	}
	list, err := model.Find[models.ContactList](ctx, *campaign.ListID)
	if err != nil {
		return nil, err
	}
	version, err := model.Find[models.TemplateVersion](ctx, *campaign.TemplateVersionID)
	if err != nil {
		return nil, err
	}
	subject := version.Subject
	if campaign.SubjectOverride != nil {
		subject = *campaign.SubjectOverride
	}
	html, err := tagged(ctx, campaign, version.HTML)
	if err != nil {
		return nil, err
	}
	compiled, err := actions.CompileTemplate(subject, html, version.Text)
	if err != nil {
		return nil, pause(ctx, &workspace, campaign, "the template doesn't compile: "+err.Error())
	}
	variants, err := model.Related[models.CampaignVariant](campaign, "variants").Get(ctx)
	if err != nil {
		return nil, err
	}
	versions := make(map[uuid.UUID]*actions.CompiledTemplate, len(variants))
	for _, variant := range variants {
		if versions[variant.ID], err = compiled.WithSubject(variant.Subject); err != nil {
			return nil, pause(ctx, &workspace, campaign, "a subject line doesn't compile: "+err.Error())
		}
	}
	replyTo, err := campaignReplyTo(ctx, campaign)
	if err != nil {
		return nil, err
	}

	return &feeding{
		campaign:  *campaign,
		workspace: workspace,
		list:      list,
		compiled:  compiled,
		versions:  versions,
		admission: admission,
		replyTo:   replyTo,
	}, nil
}

// tagged is the email's source with the campaign's UTM tags in its links, so each recipient's copy has them.
func tagged(ctx context.Context, campaign *models.Campaign, html string) (string, error) {
	if campaign.LinkTags == nil {
		return html, nil
	}
	tags := campaign.LinkTags.V
	if tags.Campaign == "" {
		tags.Campaign = str.Slug(campaign.Name)
	}
	domains, err := model.Query[models.Identity]().
		WhereEq("workspace_id", campaign.WorkspaceID).
		WhereEq("kind", models.DomainIdentity).
		Pluck[string](ctx, "name")
	if err != nil {
		return "", err
	}
	for i, domain := range domains {
		domains[i] = dns.OrganizationalDomain(domain)
	}

	return tags.Apply(html, domains), nil
}

func campaignReplyTo(ctx context.Context, campaign *models.Campaign) ([]string, error) {
	if campaign.ReplyInboxID == nil {
		return nil, nil
	}
	inbox, err := model.Query[models.Inbox]().With("identity").WhereEq("id", *campaign.ReplyInboxID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	replyTo, err := models.ReplyAddress(ctx, &inbox, inbox.Identity, models.ReplyToken{Campaign: campaign.ID})

	return []string{replyTo}, err
}

// feedDue admits as many recipients as the campaign's rate allows since it was last fed, up to one second's worth.
func feedDue(ctx context.Context, f *feeding) error {
	now := date.Now(ctx)
	if reason := holdReason(f, now); reason != "" {
		return hold(ctx, &f.campaign, reason)
	}
	if err := adjustPacing(ctx, &f.workspace, f.admission.Identity()); err != nil {
		return err
	}
	if err := pauseBadProviders(ctx, f); err != nil {
		return err
	}
	if next := f.admission.Region().NextSendAt; next != nil && next.After(now.Add(regionBacklogLimit)) {
		return nil
	}

	rate := f.campaign.Rate
	if rate <= 0 {
		return nil
	}
	burst := max(rate, 1)
	from := now.Add(-time.Second)
	if f.campaign.FedUntil != nil {
		from = *f.campaign.FedUntil
	}
	from = latest(from, now.Add(-seconds(burst/rate)))
	due := int(math.Floor(rate * now.Sub(from).Seconds()))
	if due == 0 {
		return nil
	}

	recipients, closed, err := claimDueRecipients(ctx, f, due)
	if err != nil {
		return err
	}
	if len(recipients) == 0 {
		return holdForProviders(ctx, f, closed)
	}
	if err := hold(ctx, &f.campaign, ""); err != nil {
		return err
	}
	fedUntil := from.Add(seconds(float64(len(recipients)) / rate))
	if err := model.Update(ctx, &f.campaign, db.Values{"fed_until": fedUntil}); err != nil {
		return err
	}

	eligible, err := prepareRecipients(ctx, f, recipients)
	if err != nil {
		return err
	}
	if err := giveBack(ctx, f, recipients, eligible); err != nil || len(eligible) == 0 {
		return err
	}
	firstSlot, interval, err := f.admission.ReserveSlots(ctx, len(eligible))
	if err != nil {
		return err
	}

	for i, item := range eligible {
		slot := firstSlot.Add(time.Duration(i) * interval)
		keepGoing, err := admitPrepared(ctx, f, item.recipient, item.payload, slot)
		if err != nil {
			return err
		}
		if !keepGoing {
			// The rest wait for the campaign to be resumed.
			ids := make([]uuid.UUID, 0, len(eligible)-i-1)
			for _, rest := range eligible[i+1:] {
				ids = append(ids, rest.recipient.ID)
			}
			if err := giveBack(ctx, f, recipientsOf(eligible[i:]), nil); err != nil {
				return err
			}
			return requeue(ctx, ids...)
		}
	}

	return nil
}

// claimDueRecipients takes up to n due recipients their providers may still get today and marks them sending, skipping
// ones another runner holds. It also returns the providers that may get nothing for now.
func claimDueRecipients(ctx context.Context, f *feeding, n int) (claimed []models.CampaignRecipient, closed []models.Provider, err error) {
	identity := f.admission.Identity()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		// Campaigns from the same sender share its allowance, so they take turns.
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended(?, 0))", identity.ID.String()); err != nil {
			return err
		}
		allowance, err := allowanceOf(ctx, &f.campaign, identity)
		if err != nil {
			return err
		}
		var open map[models.Provider]int
		open, closed = allowance.forTick(n)
		unreached, args := allowance.outOfReach()
		due, err := model.Query[models.CampaignRecipient]().
			WhereEq("campaign_id", f.campaign.ID).
			WhereEq("status", models.RecipientQueued).
			Where("next_attempt_at", "<=", date.Now(ctx)).
			WhereIn("provider", slices.Collect(maps.Keys(open))).
			WhereRaw("not ("+unreached+")", args...).
			OrderBy("next_attempt_at").
			Limit(n).
			LockForNoKeyUpdate().
			SkipLocked().
			Get(ctx)
		if err != nil {
			return err
		}
		taken := map[models.Provider]int{}
		ids := []uuid.UUID{}
		for _, recipient := range due {
			if taken[recipient.Provider] == open[recipient.Provider] {
				continue
			}
			taken[recipient.Provider]++
			recipient.Status = models.RecipientSending
			claimed, ids = append(claimed, recipient), append(ids, recipient.ID)
		}
		for provider, count := range taken {
			if err := models.CountSent(ctx, identity.ID, provider, count, allowance.overCap(provider, count)); err != nil {
				return err
			}
		}
		if len(ids) == 0 {
			return nil
		}
		_, err = model.Query[models.CampaignRecipient]().WhereIn("id", ids).Update(ctx, db.Values{"status": models.RecipientSending})

		return err
	})

	return claimed, closed, err
}

// giveBack returns the allowance of claimed recipients who won't get the email after all.
func giveBack(ctx context.Context, f *feeding, claimed []models.CampaignRecipient, kept []preparedRecipient) error {
	unused := map[models.Provider]int{}
	for _, recipient := range claimed {
		unused[recipient.Provider]++
	}
	for _, prepared := range kept {
		unused[prepared.recipient.Provider]--
	}
	for provider, count := range unused {
		if count == 0 {
			continue
		}
		if err := models.CountSent(ctx, f.admission.Identity().ID, provider, -count, 0); err != nil {
			return err
		}
	}

	return nil
}

// skipUnreached leaves out those a recovering provider doesn't get for now, when its owner chose not to keep them waiting.
func skipUnreached(ctx context.Context, f *feeding, allowance allowance, provider models.Provider) (int64, error) {
	unreached, args := allowance.outOfReach()

	return model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", f.campaign.ID).
		WhereEq("status", models.RecipientQueued).
		WhereEq("provider", provider).
		WhereRaw("("+unreached+")", args...).
		Update(ctx, db.Values{"status": models.RecipientSkipped, "last_error": "recovering"})
}

func recipientsOf(prepared []preparedRecipient) []models.CampaignRecipient {
	recipients := make([]models.CampaignRecipient, len(prepared))
	for i := range prepared {
		recipients[i] = *prepared[i].recipient
	}

	return recipients
}

// holdForProviders says why nobody got the campaign this tick, when every provider left has had enough for today.
func holdForProviders(ctx context.Context, f *feeding, closed []models.Provider) error {
	waiting, err := waitingAt(ctx, &f.campaign)
	if err != nil || len(waiting) == 0 {
		return errors.Join(err, hold(ctx, &f.campaign, ""))
	}
	allowance, err := allowanceOf(ctx, &f.campaign, f.admission.Identity())
	if err != nil {
		return err
	}
	for provider := range waiting {
		if allowance.standings[provider].SkipsHeld && allowance.standings[provider].Stage != nil {
			skipped, err := skipUnreached(ctx, f, allowance, provider)
			if err != nil || skipped > 0 {
				return err
			}
		}
	}
	for provider := range waiting {
		recovering := allowance.standings[provider].Stage != nil
		if !recovering && !slices.Contains(closed, provider) {
			// It may only have been skipped this second, while it gets part of the speed.
			return hold(ctx, &f.campaign, "")
		}
	}

	return hold(ctx, &f.campaign, "Waiting: "+allowance.closedReason(waiting))
}

type preparedRecipient struct {
	recipient *models.CampaignRecipient
	payload   models.Payload
}

// prepareRecipients batch-loads contacts, list statuses, and suppressions for the claimed slice, settling any
// ineligible recipients and composing payloads for the rest.
func prepareRecipients(ctx context.Context, f *feeding, recipients []models.CampaignRecipient) ([]preparedRecipient, error) {
	if f.campaign.Relayed() {
		return prepareRelayed(ctx, f, recipients)
	}
	contactIDs := make([]uuid.UUID, len(recipients))
	emails := make([]string, len(recipients))
	for i, recipient := range recipients {
		contactIDs[i] = *recipient.ContactID
		emails[i] = recipient.Email
	}

	contactRows, err := model.Query[models.Contact]().WhereIn("id", contactIDs).Get(ctx)
	if err != nil {
		return nil, err
	}
	contacts := make(map[uuid.UUID]models.Contact, len(contactRows))
	for _, contact := range contactRows {
		contacts[contact.ID] = contact
	}

	type memberStatus struct {
		ContactID uuid.UUID
		Status    models.MemberStatus
	}
	statusRows, err := db.Table("list_members").
		Select("contact_id", "status").
		WhereEq("list_id", f.list.ID).
		WhereIn("contact_id", contactIDs).
		Get[memberStatus](ctx)
	if err != nil {
		return nil, err
	}
	statuses := make(map[uuid.UUID]models.MemberStatus, len(statusRows))
	for _, row := range statusRows {
		statuses[row.ContactID] = row.Status
	}

	suppressedEmails, err := model.Related[models.Suppression](&f.workspace, "suppressions").
		WhereIn("email", emails).
		Pluck[string](ctx, "email")
	if err != nil {
		return nil, err
	}
	suppressed := setOf(suppressedEmails)

	eligible := make([]preparedRecipient, 0, len(recipients))
	for i := range recipients {
		recipient := &recipients[i]
		contact, found := contacts[*recipient.ContactID]
		if !found {
			if err := finishRecipient(ctx, recipient, models.RecipientSkipped, "contact deleted"); err != nil {
				return nil, err
			}
			continue
		}
		if reason := skipReason(&contact, statuses[contact.ID], suppressed[recipient.Email]); reason != "" {
			if err := finishRecipient(ctx, recipient, models.RecipientSkipped, reason); err != nil {
				return nil, err
			}
			continue
		}
		payload, err := compose(ctx, f, &contact, recipient)
		if err != nil {
			if err := finishRecipient(ctx, recipient, models.RecipientFailed, err.Error()); err != nil {
				return nil, err
			}
			continue
		}
		eligible = append(eligible, preparedRecipient{recipient: recipient, payload: payload})
	}

	return eligible, nil
}

// admitPrepared turns one eligible recipient into a message on the send pipeline, or settles them when refused. It
// reports false when the campaign was held and should stop for now.
func admitPrepared(ctx context.Context, f *feeding, recipient *models.CampaignRecipient, payload models.Payload, slot time.Time) (bool, error) {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		message, err := f.admission.Send(ctx, actions.Message{
			Origin:               actions.Origin{Source: models.FromCampaign},
			Payload:              payload,
			RequestDigest:        models.HashToken("campaign:" + recipient.ID.String()),
			CampaignRecipientID:  &recipient.ID,
			SendAt:               &slot,
			SkipSuppressionCheck: true,
		})
		if err != nil {
			return err
		}

		return model.Update(ctx, recipient, db.Values{"message_id": message.ID})
	})
	refused, isRefusal := errors.AsType[*actions.SendError](err)
	switch {
	case err == nil:
		return true, nil
	case !isRefusal:
		return false, err
	case refused.Code == "suppression":
		return true, finishRecipient(ctx, recipient, models.RecipientSkipped, "suppressed")
	case refused.Code == "quota":
		return false, errors.Join(requeue(ctx, recipient.ID), hold(ctx, &f.campaign, refused.Message))
	}

	return true, finishRecipient(ctx, recipient, models.RecipientFailed, refused.Message)
}

// skipReason says why someone who left, bounced or was suppressed after launch doesn't get the email.
func skipReason(contact *models.Contact, status models.MemberStatus, suppressed bool) string {
	switch {
	case contact.Status != models.ContactActive:
		return "contact isn't active"
	case status != models.MemberSubscribed:
		return "no longer subscribed"
	case suppressed:
		return "suppressed"
	}

	return ""
}

func compose(ctx context.Context, f *feeding, contact *models.Contact, recipient *models.CampaignRecipient) (models.Payload, error) {
	unsubscribeURL, err := audience.UnsubscribeURL(ctx, contact, &f.list)
	if err != nil {
		return models.Payload{}, err
	}
	preferencesURL, err := audience.PreferencesURL(ctx, contact)
	if err != nil {
		return models.Payload{}, err
	}
	vars := actions.ContactVars(contact.Email, contact.Name, contact.Attributes.V, unsubscribeURL, preferencesURL)
	compiled := f.compiled
	if recipient.VariantID != nil && f.versions[*recipient.VariantID] != nil {
		compiled = f.versions[*recipient.VariantID]
	}
	rendered, err := compiled.Render(vars)
	if err != nil {
		return models.Payload{}, err
	}

	return models.Payload{
		From:      f.campaign.FromAddress,
		To:        []string{recipient.Email},
		ReplyTo:   f.replyTo,
		Subject:   rendered.Subject,
		HTML:      &rendered.HTML,
		Text:      rendered.Text,
		Marketing: true,
		Tags: [][2]string{
			{"sesame_campaign", f.campaign.ID.String()},
			{"sesame_recipient", recipient.ID.String()},
			{"ses:feedback-id-a", feedbackID(f.campaign.ID)},
		},
		Headers: [][2]string{
			{"List-Unsubscribe", "<" + unsubscribeURL + ">"},
			{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
		},
	}, nil
}

// feedbackID is the short name a campaign goes by in Google Postmaster Tools, which groups spam complaints by it.
func feedbackID(id uuid.UUID) string { return id.String()[24:] }

// holdReason is why the campaign waits this tick without being paused, or "": it resumes by itself once the
// region's quota frees up or SES takes mail again.
func holdReason(f *feeding, now time.Time) string {
	region := f.admission.Region()
	switch {
	case region.Blocked(now):
		return "Waiting: SES stopped taking email in " + region.Region + " for now. Sesame tries again at " +
			region.BlockedUntil.UTC().Format("15:04") + " UTC."
	case region.QuotaUsedUp():
		return "Waiting: the 24-hour sending quota in " + region.Region + " is used up. Sending resumes as it frees up."
	}

	return ""
}

// hold records why the campaign waits, or clears it with "".
func hold(ctx context.Context, campaign *models.Campaign, reason string) error {
	if reason == "" && campaign.HoldReason == nil || campaign.HoldReason != nil && *campaign.HoldReason == reason {
		return nil
	}

	return model.Update(ctx, campaign, db.Values{"hold_reason": models.OptionalString(reason)})
}

func requeue(ctx context.Context, recipientIDs ...uuid.UUID) error {
	if len(recipientIDs) == 0 {
		return nil
	}
	_, err := model.Query[models.CampaignRecipient]().WhereIn("id", recipientIDs).Update(ctx, db.Values{"status": models.RecipientQueued})

	return err
}

func finishRecipient(ctx context.Context, recipient *models.CampaignRecipient, status models.RecipientStatus, reason string) error {
	values := db.Values{"status": status}
	if reason != "" {
		values["last_error"] = reason
	}

	return model.Update(ctx, recipient, values)
}

const planChanged = "Paused: plan changed. Add Marketing to keep sending."

// stopReason is why the workspace's campaigns must stop sending, or "".
func stopReason(ctx context.Context, workspace *models.Workspace) (string, error) {
	gate, err := billing.GateOf(ctx, workspace)
	switch {
	case err != nil:
		return "", err
	case !gate.CanSend():
		return billing.Required, nil
	case !gate.Has(models.Marketing):
		return planChanged, nil
	}

	return "", nil
}

// pause stops a campaign Sesame can't send right now, and tells the workspace's owners and admins why.
func pause(ctx context.Context, workspace *models.Workspace, campaign *models.Campaign, reason string) error {
	if reason == "" {
		return nil
	}
	slog.WarnContext(ctx, "campaign paused", "campaign", campaign.ID, "reason", reason)
	if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "pause_reason": reason}); err != nil {
		return err
	}
	if err := campaign.Announce(ctx, events.CampaignPaused); err != nil {
		return err
	}
	page, err := urls.Route(ctx, "campaigns.show", "workspace", workspace.Slug, "campaign", campaign.ID)
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, workspace, notifications.CampaignPaused{
		Workspace: workspace.Name, Campaign: campaign.Name, Reason: reason, URL: page,
	})
}

// giveUpStale marks recipients claimed long ago that never became a message as uncertain: the feeder stopped
// between the two, so they're never resent. Recipients with a message settle when it does.
func giveUpStale(ctx context.Context, campaignID uuid.UUID) error {
	seconds, err := models.Policy[int](ctx, models.PolicySendStaleClaimSeconds)
	if err != nil {
		return err
	}
	_, err = model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", campaignID).
		WhereEq("status", models.RecipientSending).
		WhereNull("message_id").
		Where("updated_at", "<", date.Now(ctx).Add(-time.Duration(seconds)*time.Second)).
		Update(ctx, db.Values{"status": models.RecipientUncertain, "last_error": "recovered_stale_claim"})

	return err
}

func setOf(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}

	return set
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
