package actions

import (
	"context"
	"log/slog"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"uuid"

	"app/internal/billing"
	"app/models"
)

// CampaignReady checks what a campaign needs to start, at launch and again when a scheduled one comes due. A
// non-empty reason means it can't start.
func CampaignReady(ctx context.Context, campaign *models.Campaign) (sender models.Identity, reason string, err error) {
	if !publicAppURL(config.From(ctx).App.URL) {
		return sender, "Sesame needs a public https address (APP_URL) so unsubscribe links work.", nil
	}
	workspace, err := model.Find[models.Workspace](ctx, campaign.WorkspaceID)
	if err != nil {
		return sender, "", err
	}
	if allowed, err := billing.CanSend(ctx, &workspace); err != nil || !allowed {
		return sender, billing.Required, err
	}
	if has, err := billing.Has(ctx, &workspace, models.Marketing); err != nil || !has {
		return sender, billing.MarketingRequired, err
	}
	sender, err = model.Related[models.Identity](&workspace, "identities").Scope(models.SendsAs(campaign.FromAddress)).First(ctx)
	if db.IsNotFound(err) {
		return sender, campaign.FromAddress + " isn't a verified sender any more.", nil
	} else if err != nil {
		return sender, "", err
	}
	approved, err := model.Query[models.TemplateApproval]().WhereEq("template_version_id", campaign.TemplateVersionID).Exists(ctx)
	if err != nil {
		return sender, "", err
	}
	if !approved {
		return sender, "This version of the email isn't approved.", nil
	}

	return sender, "", nil
}

func publicAppURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := parsed.Hostname()

	return parsed.Scheme == "https" || host == "localhost" || host == "127.0.0.1" || strings.HasSuffix(host, ".test")
}

// LaunchDraft schedules the draft, or starts it when it has no time set, once its sender can still send.
func LaunchDraft(ctx context.Context, campaign *models.Campaign) error {
	sender, reason, err := CampaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		return Invalid("campaign", reason)
	}

	return LaunchCampaign(ctx, campaign, &sender)
}

// LaunchCampaign starts the campaign now, or holds it until its time comes.
func LaunchCampaign(ctx context.Context, campaign *models.Campaign, sender *models.Identity) error {
	if campaign.ScheduledAt != nil && campaign.ScheduledAt.After(date.Now(ctx)) {
		return model.Update(ctx, campaign, db.Values{"status": models.CampaignScheduled})
	}

	return StartCampaign(ctx, campaign, sender)
}

// StartCampaign expands the audience into recipients once: subscribed, active, not suppressed. A second call
// does nothing.
func StartCampaign(ctx context.Context, campaign *models.Campaign, sender *models.Identity) error {
	now := date.Now(ctx)
	total, err := db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		claimed, err := model.Query[models.Campaign]().
			WhereEq("id", campaign.ID).
			WhereIn("status", []models.CampaignStatus{models.CampaignDraft, models.CampaignScheduled}).
			Update(ctx, db.Values{"status": models.CampaignSending, "started_at": now, "identity_id": sender.ID, "region": sender.Region})
		if err != nil || claimed == 0 {
			return -1, err
		}

		inserted, err := db.Exec(ctx, `
			insert into campaign_recipients
				(id, campaign_id, workspace_id, contact_id, email, status, next_attempt_at, created_at, updated_at)
			select gen_random_uuid(), ?, ?, contacts.id, contacts.email, ?, ?, ?, ?
			from list_members join contacts on contacts.id = list_members.contact_id
			where list_members.list_id = ? and list_members.status = ?
			  and contacts.status = ?
			  and not exists (select 1 from suppressions
			                  where suppressions.workspace_id = ? and suppressions.email = contacts.email)
			on conflict do nothing`,
			campaign.ID, campaign.WorkspaceID, models.RecipientQueued, now, now, now,
			campaign.ListID, models.MemberSubscribed, models.ContactActive, campaign.WorkspaceID)
		if err != nil {
			return 0, err
		}
		total, err := inserted.RowsAffected()
		if err != nil {
			return 0, err
		}
		_, err = model.Query[models.Campaign]().WhereEq("id", campaign.ID).Update(ctx, db.Values{"total": total})

		return total, err
	})
	if err != nil {
		return err
	}

	if *campaign, err = model.Find[models.Campaign](ctx, campaign.ID); err != nil {
		return err
	}
	if total == 0 {
		return model.Update(ctx, campaign, db.Values{"status": models.CampaignCompleted, "completed_at": now})
	}

	return nil
}

// LaunchDueCampaigns starts scheduled campaigns whose time has come; one that can no longer start is paused with
// the reason logged.
func LaunchDueCampaigns(ctx context.Context) error {
	due, err := model.Query[models.Campaign]().
		WhereEq("status", models.CampaignScheduled).
		Where("scheduled_at", "<=", date.Now(ctx)).
		Get(ctx)
	if err != nil {
		return err
	}

	for i := range due {
		campaign := &due[i]
		sender, reason, err := CampaignReady(ctx, campaign)
		if err != nil {
			return err
		}
		if reason != "" {
			slog.WarnContext(ctx, "scheduled campaign couldn't start", "campaign", campaign.ID, "reason", reason)
			err = model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused})
		} else {
			err = StartCampaign(ctx, campaign, &sender)
		}
		if err != nil {
			return err
		}
	}

	return nil
}

// FinishCampaignIfDone brings the counters up to date, and completes the campaign once nobody is waiting or in flight.
func FinishCampaignIfDone(ctx context.Context, campaignID uuid.UUID) error {
	now := date.Now(ctx)
	_, err := db.Exec(ctx, `
		update campaigns set
			sent = (select count(*) from campaign_recipients where campaign_id = campaigns.id and status = ?),
			failed = (select count(*) from campaign_recipients where campaign_id = campaigns.id and status = ?),
			uncertain = (select count(*) from campaign_recipients where campaign_id = campaigns.id and status = ?),
			updated_at = ?
		where id = ?`,
		models.RecipientSent, models.RecipientFailed, models.RecipientUncertain, now, campaignID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update campaigns set status = ?, completed_at = ?
		where id = ? and status = ?
		  and not exists (select 1 from campaign_recipients where campaign_id = campaigns.id and status in (?, ?))`,
		models.CampaignCompleted, now, campaignID, models.CampaignSending, models.RecipientQueued, models.RecipientSending)

	return err
}

// PauseCampaign stops sending until someone resumes it; queued recipients stay queued.
func PauseCampaign(ctx context.Context, campaign *models.Campaign, user *models.User) (bool, error) {
	if campaign.Status != models.CampaignSending && campaign.Status != models.CampaignScheduled {
		return false, nil
	}

	return true, model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "paused_by": user.ID, "pause_reason": nil})
}

// ResumeCampaign picks up where it stopped, after checking it can still send. One paused before it started
// launches afresh. A non-empty reason means it can't resume.
func ResumeCampaign(ctx context.Context, campaign *models.Campaign) (string, error) {
	if campaign.Status != models.CampaignPaused {
		return "This campaign isn't paused.", nil
	}
	sender, reason, err := CampaignReady(ctx, campaign)
	if err != nil || reason != "" {
		return reason, err
	}

	if campaign.StartedAt == nil {
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignDraft}); err != nil {
			return "", err
		}
		return "", LaunchCampaign(ctx, campaign, &sender)
	}
	if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignSending, "paused_by": nil, "pause_reason": nil}); err != nil {
		return "", err
	}

	return "", FinishCampaignIfDone(ctx, campaign.ID)
}

// CancelCampaign ends the campaign; nobody still waiting gets the email.
func CancelCampaign(ctx context.Context, campaign *models.Campaign) (bool, error) {
	switch campaign.Status {
	case models.CampaignScheduled, models.CampaignSending, models.CampaignPaused:
	default:
		return false, nil
	}
	now := date.Now(ctx)

	return true, db.Transaction(ctx, func(ctx context.Context) error {
		_, err := recipientsOf(campaign.ID, models.RecipientQueued).Update(ctx, db.Values{"status": models.RecipientCancelled})
		if err != nil {
			return err
		}

		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignCancelled, "completed_at": now}); err != nil {
			return err
		}

		return FinishCampaignIfDone(ctx, campaign.ID)
	})
}

// RetryFailedRecipients puts every failed recipient back in the queue for a fresh set of tries.
func RetryFailedRecipients(ctx context.Context, campaign *models.Campaign) (int64, error) {
	switch campaign.Status {
	case models.CampaignSending, models.CampaignPaused, models.CampaignCompleted:
	default:
		return 0, nil
	}
	retried, err := moveFailed(ctx, campaign.ID, models.RecipientQueued)
	if err != nil {
		return 0, err
	}
	if retried > 0 && campaign.Status == models.CampaignCompleted {
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignSending, "completed_at": nil}); err != nil {
			return 0, err
		}
	}

	return retried, reloadAfterFinish(ctx, campaign)
}

// DiscardFailedRecipients gives up on every failed recipient for good, emptying the dead-letter list.
func DiscardFailedRecipients(ctx context.Context, campaign *models.Campaign) (int64, error) {
	discarded, err := moveFailed(ctx, campaign.ID, models.RecipientSkipped)
	if err != nil {
		return 0, err
	}

	return discarded, reloadAfterFinish(ctx, campaign)
}

func moveFailed(ctx context.Context, campaignID uuid.UUID, status models.RecipientStatus) (int64, error) {
	return recipientsOf(campaignID, models.RecipientFailed).
		Update(ctx, db.Values{"status": status, "attempts": 0, "next_attempt_at": date.Now(ctx)})
}

func recipientsOf(campaignID uuid.UUID, status models.RecipientStatus) *model.Builder[models.CampaignRecipient] {
	return model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaignID).WhereEq("status", status)
}

func reloadAfterFinish(ctx context.Context, campaign *models.Campaign) error {
	if err := FinishCampaignIfDone(ctx, campaign.ID); err != nil {
		return err
	}
	reloaded, err := model.Find[models.Campaign](ctx, campaign.ID)
	*campaign = reloaded

	return err
}
