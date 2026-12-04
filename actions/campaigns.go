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
		claimed, err := db.Exec(ctx, `
			update campaigns set status = ?, started_at = ?, identity_id = ?, region = ?, updated_at = ?
			where id = ? and status in (?, ?)`,
			models.CampaignSending, now, sender.ID, sender.Region, now,
			campaign.ID, models.CampaignDraft, models.CampaignScheduled)
		if err != nil {
			return 0, err
		}
		if n, err := claimed.RowsAffected(); err != nil || n == 0 {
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
		_, err = db.Exec(ctx, `update campaigns set total = ? where id = ?`, total, campaign.ID)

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
