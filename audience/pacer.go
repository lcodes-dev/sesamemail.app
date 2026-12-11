package audience

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/actions"
	"app/aws"
	"app/billing"
	"app/models"
	"app/services"
)

// retryDelays is how long a throttled recipient waits before each retry; once these run out it fails.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// pacing is everything a campaign's sends share, loaded once per tick.
type pacing struct {
	campaign  models.Campaign
	workspace models.Workspace
	list      models.ContactList
	version   models.TemplateVersion
	region    models.ConnectionRegion
	target    aws.Target
	replyTo   []string
}

// Pace is one tick: each sending campaign sends what its rate allows since the last tick, then finishes if nothing
// is left.
func Pace(ctx context.Context) error {
	campaigns, err := model.Query[models.Campaign]().WhereEq("status", models.CampaignSending).OrderBy("started_at").Get(ctx)
	if err != nil {
		return err
	}

	for i := range campaigns {
		id := campaigns[i].ID
		if err := giveUpStale(ctx, id); err != nil {
			return err
		}
		r, err := prepare(ctx, &campaigns[i])
		if err != nil {
			return err
		}
		if r != nil {
			if err := sendDue(ctx, r); err != nil {
				return err
			}
		}
		if err := actions.FinishCampaignIfDone(ctx, id); err != nil {
			return err
		}
	}

	return nil
}

func prepare(ctx context.Context, campaign *models.Campaign) (*pacing, error) {
	workspace, err := model.Find[models.Workspace](ctx, campaign.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if workspace.SendingStatus == models.Paused {
		return nil, pause(ctx, campaign, "the workspace can't send right now")
	}
	region, err := workspace.Regions().WhereEq("region", campaign.Region).First(ctx)
	if db.IsNotFound(err) || err == nil && region.MktgConfigSet == nil {
		return nil, pause(ctx, campaign, "the sending region isn't ready")
	} else if err != nil {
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
	var replyTo []string
	if campaign.ReplyInboxID != nil {
		inbox, err := model.Query[models.Inbox]().With("identity").WhereEq("id", *campaign.ReplyInboxID).First(ctx)
		if err == nil {
			replyTo = []string{models.ReplyAddress(&inbox, inbox.Identity.Name, models.ReplyToken{Campaign: campaign.ID})}
		} else if !db.IsNotFound(err) {
			return nil, err
		}
	}

	return &pacing{
		replyTo:   replyTo,
		campaign:  *campaign,
		workspace: workspace,
		list:      list,
		version:   version,
		region:    region,
		target:    region.Target(),
	}, nil
}

func sendDue(ctx context.Context, r *pacing) error {
	bucket := models.RateBucket{Key: "campaign:" + r.campaign.ID.String(), Rate: r.campaign.Rate, Burst: max(r.campaign.Rate, 1)}

	for {
		taken, err := bucket.Take(ctx)
		if err != nil || !taken {
			return err
		}
		recipient, err := claim(ctx, r.campaign.ID)
		if err != nil || recipient == nil {
			return err
		}
		more, err := send(ctx, r, recipient)
		if err != nil || !more {
			return err
		}
	}
}

// claim takes the next due recipient, skipping ones another runner holds.
func claim(ctx context.Context, campaignID uuid.UUID) (*models.CampaignRecipient, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.CampaignRecipient, error) {
		recipient, err := model.Query[models.CampaignRecipient]().
			WhereEq("campaign_id", campaignID).
			WhereEq("status", models.RecipientQueued).
			Where("next_attempt_at", "<=", date.Now(ctx)).
			OrderBy("next_attempt_at").
			LockForUpdate().
			SkipLocked().
			First(ctx)
		if db.IsNotFound(err) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}

		return &recipient, model.Update(ctx, &recipient, db.Values{"status": models.RecipientSending})
	})
}

// send sends one recipient's email and records what happened. It reports false when this campaign should stop for
// this tick.
func send(ctx context.Context, r *pacing, recipient *models.CampaignRecipient) (bool, error) {
	contact, err := model.Find[models.Contact](ctx, recipient.ContactID)
	if db.IsNotFound(err) {
		return true, settle(ctx, recipient, models.RecipientSkipped, "contact deleted")
	} else if err != nil {
		return false, err
	}
	reason, err := skipReason(ctx, r, &contact)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return true, settle(ctx, recipient, models.RecipientSkipped, reason)
	}
	allowed, err := regionRateAllows(ctx, &r.region)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, requeue(ctx, recipient, date.Now(ctx))
	}
	stop, err := stopReason(ctx, &r.workspace)
	if err != nil {
		return false, err
	}
	if stop != "" {
		if err := requeue(ctx, recipient, date.Now(ctx)); err != nil {
			return false, err
		}
		return false, pause(ctx, &r.campaign, stop)
	}

	email, err := compose(ctx, r, &contact, recipient)
	if err != nil {
		return true, settle(ctx, recipient, models.RecipientFailed, err.Error())
	}
	driver, err := services.From(ctx).AWS()
	if err != nil {
		return false, err
	}

	outcome, err := driver.SendEmail(ctx, r.target, email)
	if err != nil {
		// The email never left Sesame, so it goes back in line for a later tick.
		laravel.Report(ctx, fmt.Errorf("send campaign %s to recipient %s: %w", recipient.CampaignID, recipient.ID, err))
		return false, retryLater(ctx, recipient)
	}
	switch outcome.Kind {
	case aws.Accepted:
		return true, model.Update(ctx, recipient, db.Values{
			"status": models.RecipientSent, "ses_message_id": outcome.MessageID, "sent_at": date.Now(ctx),
		})
	case aws.Throttled:
		return false, retryLater(ctx, recipient)
	case aws.Rejected:
		return true, settle(ctx, recipient, models.RecipientFailed, outcome.Code+": "+outcome.Message)
	default:
		// SES may have the email, so sending again could deliver it twice.
		return true, settle(ctx, recipient, models.RecipientUncertain, "transport_ambiguous")
	}
}

// skipReason says why someone who left, bounced or was suppressed after launch doesn't get the email.
func skipReason(ctx context.Context, r *pacing, contact *models.Contact) (string, error) {
	if contact.Status != models.ContactActive {
		return "contact isn't active", nil
	}
	status, err := MemberStatusOf(ctx, &r.list, contact.ID)
	if err != nil {
		return "", err
	}
	if status != models.MemberSubscribed {
		return "no longer subscribed", nil
	}
	suppressed, err := model.Related[models.Suppression](&r.workspace, "suppressions").WhereEq("email", contact.Email).Exists(ctx)
	if err != nil || !suppressed {
		return "", err
	}

	return "suppressed", nil
}

func compose(ctx context.Context, r *pacing, contact *models.Contact, recipient *models.CampaignRecipient) (aws.OutgoingEmail, error) {
	unsubscribeURL, err := UnsubscribeURL(ctx, contact, &r.list)
	if err != nil {
		return aws.OutgoingEmail{}, err
	}
	preferencesURL, err := PreferencesURL(ctx, contact)
	if err != nil {
		return aws.OutgoingEmail{}, err
	}
	vars := actions.ContactVars(contact.Email, contact.Name, contact.Attributes.V, unsubscribeURL, preferencesURL)
	subject := r.version.Subject
	if r.campaign.SubjectOverride != nil {
		subject = *r.campaign.SubjectOverride
	}
	rendered, err := actions.RenderParts(subject, r.version.HTML, r.version.Text, vars)
	if err != nil {
		return aws.OutgoingEmail{}, err
	}
	return aws.OutgoingEmail{
		From:             r.campaign.FromAddress,
		To:               []string{recipient.Email},
		ReplyTo:          r.replyTo,
		Subject:          rendered.Subject,
		HTML:             &rendered.HTML,
		Text:             rendered.Text,
		ConfigurationSet: *r.region.MktgConfigSet,
		Tags: [][2]string{
			{"sesame_campaign", r.campaign.ID.String()},
			{"sesame_recipient", recipient.ID.String()},
			{"sesame_workspace", r.workspace.Slug},
		},
		Headers: [][2]string{
			{"List-Unsubscribe", "<" + unsubscribeURL + ">"},
			{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
		},
	}, nil
}

func retryLater(ctx context.Context, recipient *models.CampaignRecipient) error {
	attempts := recipient.Attempts + 1
	if attempts > len(retryDelays) {
		if err := model.Update(ctx, recipient, db.Values{"attempts": attempts}); err != nil {
			return err
		}
		return settle(ctx, recipient, models.RecipientFailed, "throttled")
	}
	if err := model.Update(ctx, recipient, db.Values{"attempts": attempts, "last_error": "throttled"}); err != nil {
		return err
	}

	return requeue(ctx, recipient, date.Now(ctx).Add(retryDelays[attempts-1]))
}

func requeue(ctx context.Context, recipient *models.CampaignRecipient, at time.Time) error {
	return model.Update(ctx, recipient, db.Values{"status": models.RecipientQueued, "next_attempt_at": at})
}

func settle(ctx context.Context, recipient *models.CampaignRecipient, status models.RecipientStatus, reason string) error {
	values := db.Values{"status": status}
	if reason != "" {
		values["last_error"] = reason
	}

	return model.Update(ctx, recipient, values)
}

const planChanged = "Paused: plan changed. Add Marketing to keep sending."

// stopReason is why the workspace's campaigns must stop sending, or "".
func stopReason(ctx context.Context, workspace *models.Workspace) (string, error) {
	if allowed, err := billing.CanSend(ctx, workspace); err != nil || !allowed {
		return billing.Required, err
	}
	if has, err := billing.Has(ctx, workspace, models.Marketing); err != nil || !has {
		return planChanged, err
	}

	return "", nil
}

func pause(ctx context.Context, campaign *models.Campaign, reason string) error {
	slog.WarnContext(ctx, "campaign paused", "campaign", campaign.ID, "reason", reason)

	return model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "pause_reason": reason})
}

// giveUpStale marks recipients claimed long ago and never settled as uncertain: they may or may not have reached
// SES, so they're never resent.
func giveUpStale(ctx context.Context, campaignID uuid.UUID) error {
	seconds, err := models.Policy[int](ctx, "send.stale_claim_seconds")
	if err != nil {
		return err
	}
	_, err = model.Query[models.CampaignRecipient]().
		WhereEq("campaign_id", campaignID).
		WhereEq("status", models.RecipientSending).
		Where("updated_at", "<", date.Now(ctx).Add(-time.Duration(seconds)*time.Second)).
		Update(ctx, db.Values{"status": models.RecipientUncertain, "last_error": "recovered_stale_claim"})

	return err
}

func regionRateAllows(ctx context.Context, region *models.ConnectionRegion) (bool, error) {
	fraction, err := models.Policy[float64](ctx, "send.account_rate_fraction")
	if err != nil {
		return false, err
	}
	rate := region.MaxRate * fraction

	return models.RateBucket{Key: "send:" + region.ID.String(), Rate: rate, Burst: max(rate, 1)}.Take(ctx)
}
