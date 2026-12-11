package audience

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"uuid"

	"app/actions"
	"app/billing"
	"app/models"
	"app/notifications"
	"app/ses/sending"
)

// regionBacklogLimit is how far ahead a region's send slots may be booked before campaigns stop feeding it, so
// transactional mail sent meanwhile isn't stuck behind a whole campaign.
const regionBacklogLimit = 5 * time.Second

// feeding is everything a campaign's emails share, loaded once per tick.
type feeding struct {
	campaign  models.Campaign
	workspace models.Workspace
	list      models.ContactList
	version   models.TemplateVersion
	admission *actions.Admission
	replyTo   []string
	warmup    sending.Warmup
}

// Feed is one tick: each sending campaign hands the recipients its rate allows since the last tick to the send
// pipeline, as messages like any other email, then finishes if nothing is left.
func Feed(ctx context.Context) error {
	campaigns, err := model.Query[models.Campaign]().WhereEq("status", models.CampaignSending).OrderBy("started_at").Get(ctx)
	if err != nil {
		return err
	}

	for i := range campaigns {
		campaign := &campaigns[i]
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
		if err := models.FinishCampaignIfDone(ctx, campaign.ID); err != nil {
			return err
		}
	}

	return nil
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
	if stop, err := sending.CampaignStopReason(ctx, campaign); err != nil || stop != "" {
		if err != nil {
			return nil, err
		}
		if err := model.Update(ctx, campaign, db.Values{"health_stop": models.HealthStopped}); err != nil {
			return nil, err
		}
		return nil, pause(ctx, &workspace, campaign, stop)
	}
	warmup, err := sending.WarmupOf(ctx, admission.Identity().ID)
	if err != nil {
		return nil, err
	}
	list, err := model.Find[models.ContactList](ctx, campaign.ListID)
	if err != nil {
		return nil, err
	}
	version, err := model.Find[models.TemplateVersion](ctx, campaign.TemplateVersionID)
	if err != nil {
		return nil, err
	}
	replyTo, err := campaignReplyTo(ctx, campaign)
	if err != nil {
		return nil, err
	}

	return &feeding{
		campaign:  *campaign,
		workspace: workspace,
		list:      list,
		version:   version,
		admission: admission,
		replyTo:   replyTo,
		warmup:    warmup,
	}, nil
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
	if err := hold(ctx, &f.campaign, ""); err != nil {
		return err
	}
	if next := f.admission.Region().NextSendAt; next != nil && next.After(now.Add(regionBacklogLimit)) {
		return nil
	}

	rate := f.campaign.Rate
	burst := max(rate, 1)
	from := now.Add(-time.Second)
	if f.campaign.FedUntil != nil {
		from = *f.campaign.FedUntil
	}
	from = latest(from, now.Add(-seconds(burst/rate)))
	due := min(int(math.Floor(rate*now.Sub(from).Seconds())), f.warmup.Left())
	if due == 0 {
		return nil
	}

	recipients, err := claimDueRecipients(ctx, f.campaign.ID, due)
	if err != nil || len(recipients) == 0 {
		return err
	}
	fedUntil := from.Add(seconds(float64(len(recipients)) / rate))
	if err := model.Update(ctx, &f.campaign, db.Values{"fed_until": fedUntil}); err != nil {
		return err
	}

	for i := range recipients {
		keepGoing, err := admitRecipient(ctx, f, &recipients[i])
		if err != nil {
			return err
		}
		if !keepGoing {
			// The rest wait for the campaign to be resumed.
			ids := make([]uuid.UUID, 0, len(recipients)-i-1)
			for _, recipient := range recipients[i+1:] {
				ids = append(ids, recipient.ID)
			}
			return requeue(ctx, ids...)
		}
	}

	return nil
}

// claimDueRecipients takes up to n due recipients and marks them sending, skipping ones another runner holds.
func claimDueRecipients(ctx context.Context, campaignID uuid.UUID, n int) ([]models.CampaignRecipient, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]models.CampaignRecipient, error) {
		recipients, err := model.Query[models.CampaignRecipient]().
			WhereEq("campaign_id", campaignID).
			WhereEq("status", models.RecipientQueued).
			Where("next_attempt_at", "<=", date.Now(ctx)).
			OrderBy("next_attempt_at").
			Limit(n).
			LockForUpdate().
			SkipLocked().
			Get(ctx)
		if err != nil || len(recipients) == 0 {
			return nil, err
		}
		ids := make([]uuid.UUID, len(recipients))
		for i := range recipients {
			ids[i] = recipients[i].ID
			recipients[i].Status = models.RecipientSending
		}
		_, err = model.Query[models.CampaignRecipient]().WhereIn("id", ids).Update(ctx, db.Values{"status": models.RecipientSending})

		return recipients, err
	})
}

// admitRecipient turns one recipient into a message on the send pipeline, or settles them when they won't get one. It
// reports false when the campaign was paused and should stop for now.
func admitRecipient(ctx context.Context, f *feeding, recipient *models.CampaignRecipient) (bool, error) {
	contact, err := model.Find[models.Contact](ctx, recipient.ContactID)
	if db.IsNotFound(err) {
		return true, finishRecipient(ctx, recipient, models.RecipientSkipped, "contact deleted")
	} else if err != nil {
		return false, err
	}
	reason, err := skipReason(ctx, f, &contact)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return true, finishRecipient(ctx, recipient, models.RecipientSkipped, reason)
	}
	payload, err := compose(ctx, f, &contact, recipient)
	if err != nil {
		return true, finishRecipient(ctx, recipient, models.RecipientFailed, err.Error())
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		message, err := f.admission.Send(ctx, actions.Message{
			Origin:              actions.Origin{Source: models.FromCampaign},
			Payload:             payload,
			RequestDigest:       models.HashToken("campaign:" + recipient.ID.String()),
			CampaignRecipientID: &recipient.ID,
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
func skipReason(ctx context.Context, f *feeding, contact *models.Contact) (string, error) {
	if contact.Status != models.ContactActive {
		return "contact isn't active", nil
	}
	status, err := MemberStatusOf(ctx, &f.list, contact.ID)
	if err != nil {
		return "", err
	}
	if status != models.MemberSubscribed {
		return "no longer subscribed", nil
	}

	return "", nil
}

func compose(ctx context.Context, f *feeding, contact *models.Contact, recipient *models.CampaignRecipient) (models.Payload, error) {
	unsubscribeURL, err := UnsubscribeURL(ctx, contact, &f.list)
	if err != nil {
		return models.Payload{}, err
	}
	preferencesURL, err := PreferencesURL(ctx, contact)
	if err != nil {
		return models.Payload{}, err
	}
	vars := actions.ContactVars(contact.Email, contact.Name, contact.Attributes.V, unsubscribeURL, preferencesURL)
	subject := f.version.Subject
	if f.campaign.SubjectOverride != nil {
		subject = *f.campaign.SubjectOverride
	}
	rendered, err := actions.RenderParts(subject, f.version.HTML, f.version.Text, vars)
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
		},
		Headers: [][2]string{
			{"List-Unsubscribe", "<" + unsubscribeURL + ">"},
			{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
		},
	}, nil
}

// holdReason is why the campaign waits this tick without being paused, or "": it resumes by itself once the
// region's quota frees up, SES takes mail again, or the next day's warm-up allowance starts.
func holdReason(f *feeding, now time.Time) string {
	region := f.admission.Region()
	switch {
	case region.Blocked(now):
		return "Waiting: SES stopped taking email in " + region.Region + " for now. Sesame tries again at " +
			region.BlockedUntil.UTC().Format("15:04") + " UTC."
	case region.QuotaUsedUp():
		return "Waiting: the 24-hour sending quota in " + region.Region + " is used up. Sending resumes as it frees up."
	case f.warmup.Limited && f.warmup.Left() == 0:
		return fmt.Sprintf("Warming up %s: it sent its %d emails for today. The rest go out from midnight UTC.",
			f.admission.Identity().Name, f.warmup.Cap)
	}

	return ""
}

// hold records why the campaign waits, or clears it with "".
func hold(ctx context.Context, campaign *models.Campaign, reason string) error {
	if reason == "" && campaign.HoldReason == nil || campaign.HoldReason != nil && *campaign.HoldReason == reason {
		return nil
	}
	var value *string
	if reason != "" {
		value = &reason
	}

	return model.Update(ctx, campaign, db.Values{"hold_reason": value})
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
	page, err := urls.Route(ctx, "campaigns.show", "workspace", workspace.Slug, "campaign", campaign.ID)
	if err != nil {
		return err
	}

	return notifications.TellManagers(ctx, workspace, notifications.CampaignPaused{
		Workspace: workspace.Name, Campaign: campaign.Name, Reason: reason, URL: page,
	})
}

// giveUpStale marks recipients claimed long ago that never became a message as uncertain: the feeder stopped
// between the two, so they're never resent. Recipients with a message settle when it does.
func giveUpStale(ctx context.Context, campaignID uuid.UUID) error {
	seconds, err := models.Policy[int](ctx, "send.stale_claim_seconds")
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

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
