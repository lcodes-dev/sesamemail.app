package actions

import (
	"context"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"uuid"

	"app/billing"
	"app/dns"
	"app/events"
	"app/links"
	"app/models"
	"app/services"
)

type NewCampaign struct {
	Name              string
	ListID            uuid.UUID
	FromAddress       string
	TemplateVersionID uuid.UUID
	SubjectOverride   *string
	ReplyInboxID      *uuid.UUID
	ScheduledAt       *time.Time
	SkipUnengaged     *bool
	LinkTags          *links.Tags
	Launch            bool
	// SendAnyway launches it although some of its links don't work.
	SendAnyway bool
}

// CreateCampaign validates the approved template, sender, and optional reply inbox, creates the campaign in one
// insert, and launches it when requested — all in one transaction.
func CreateCampaign(ctx context.Context, workspace *models.Workspace, user *models.User, input NewCampaign) (models.Campaign, error) {
	approved, err := model.Related[models.Template](workspace, "templates").
		WhereEq("kind", models.TemplateMarketing).
		WhereEq("approved_version_id", input.TemplateVersionID).
		Exists(ctx)
	if err != nil {
		return models.Campaign{}, err
	}
	if !approved {
		return models.Campaign{}, Invalid("template_version_id", "Pick an approved marketing email.")
	}

	sender, err := model.Related[models.Identity](workspace, "identities").Scope(models.SendsAs(input.FromAddress)).First(ctx)
	if db.IsNotFound(err) {
		return models.Campaign{}, Invalid("from_address", input.FromAddress+" isn't a verified sender of this workspace.")
	} else if err != nil {
		return models.Campaign{}, err
	}

	if input.ReplyInboxID != nil {
		gate, err := billing.GateOf(ctx, workspace)
		if err != nil {
			return models.Campaign{}, err
		}
		allowed := gate.Has(models.Mailboxes)
		if allowed {
			allowed, err = model.Related[models.Inbox](workspace, "inboxes").WhereEq("id", *input.ReplyInboxID).Exists(ctx)
			if err != nil {
				return models.Campaign{}, err
			}
		}
		if !allowed {
			return models.Campaign{}, Invalid("reply_inbox_id", "Pick one of this workspace's inboxes.")
		}
	}

	if input.Launch {
		if reason, err := launchReady(ctx, workspace, &sender, input.FromAddress); err != nil {
			return models.Campaign{}, err
		} else if reason != "" {
			return models.Campaign{}, Invalid("campaign", reason)
		}
		if !input.SendAnyway {
			if err := refuseBrokenLinks(ctx, input.TemplateVersionID); err != nil {
				return models.Campaign{}, err
			}
		}
	}

	subjectOverride := input.SubjectOverride
	if subjectOverride != nil && strings.TrimSpace(*subjectOverride) == "" {
		subjectOverride = nil
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Campaign, error) {
		campaign := models.Campaign{
			WorkspaceID:       workspace.ID,
			Name:              input.Name,
			Status:            models.CampaignDraft,
			ListID:            input.ListID,
			TemplateVersionID: input.TemplateVersionID,
			FromAddress:       input.FromAddress,
			IdentityID:        &sender.ID,
			Region:            sender.Region,
			SubjectOverride:   subjectOverride,
			ReplyInboxID:      input.ReplyInboxID,
			ScheduledAt:       input.ScheduledAt,
			SkipUnengaged:     input.SkipUnengaged,
			LinkTags:          linkTags(input.LinkTags),
			SendsBrokenLinks:  input.Launch && input.SendAnyway,
			CreatedBy:         &user.ID,
		}
		if err := model.Create(ctx, &campaign); err != nil {
			return campaign, err
		}
		if campaign.SendsBrokenLinks {
			if err := auditBrokenLinks(ctx, &campaign, user); err != nil {
				return campaign, err
			}
		}
		if input.Launch {
			if err := LaunchCampaign(ctx, &campaign, &sender); err != nil {
				return campaign, err
			}
		}

		return campaign, nil
	})
}

// campaignReady checks what a campaign needs to start, at launch and again when a scheduled one comes due. A
// non-empty reason means it can't start.
func campaignReady(ctx context.Context, campaign *models.Campaign) (sender models.Identity, reason string, err error) {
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
	if reason, err := launchReady(ctx, &workspace, &sender, campaign.FromAddress); err != nil || reason != "" {
		return sender, reason, err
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

func launchReady(ctx context.Context, workspace *models.Workspace, sender *models.Identity, from string) (string, error) {
	if !publicAppURL(config.From(ctx).App.URL) {
		return "Sesame needs a public https address (APP_URL) so unsubscribe links work.", nil
	}
	gate, err := billing.GateOf(ctx, workspace)
	switch {
	case err != nil:
		return "", err
	case !gate.CanSend():
		return billing.Required, nil
	case !gate.Has(models.Marketing):
		return billing.MarketingRequired, nil
	}

	return authenticationGap(ctx, workspace, sender, from)
}

// authenticationGap is why the campaign's mail would fail DMARC, or "". Gmail, Yahoo and Microsoft reject bulk mail
// that fails it: the From domain needs a DMARC record and DKIM signatures of its own, which SES adds only for a
// verified domain, not for a lone verified address.
func authenticationGap(ctx context.Context, workspace *models.Workspace, sender *models.Identity, from string) (string, error) {
	domain := dns.DomainOf(from)
	if sender.Kind != models.DomainIdentity {
		signed, err := model.Related[models.Identity](workspace, "identities").
			WhereEq("kind", models.DomainIdentity).
			WhereEq("name", domain).
			WhereEq("region", sender.Region).
			WhereEq("status", models.IdentityVerified).
			Exists(ctx)
		if err != nil {
			return "", err
		}
		if !signed {
			return "Verify " + domain + " as a domain before sending campaigns from " + from +
				": without it the emails aren't DKIM-signed as " + domain + ", and Gmail and Yahoo reject bulk mail that fails DMARC.", nil
		}
	}

	published, err := dns.HasDmarc(ctx, services.From(ctx).DNS, domain)
	if err != nil {
		// A resolver hiccup shouldn't stop a launch; the mailbox providers will check DMARC themselves.
		slog.WarnContext(ctx, "couldn't look up DMARC", "domain", domain, "error", err)
		return "", nil
	}
	if !published {
		return "Add a DMARC record for " + dns.OrganizationalDomain(domain) + " before sending campaigns: a TXT record at _dmarc." +
			dns.OrganizationalDomain(domain) + " with " + dns.StarterDmarc + ". Gmail and Yahoo reject bulk mail without one.", nil
	}

	return "", nil
}

// refuseBrokenLinks stops a launch over links that don't work, on a field of its own so the form can offer to send
// anyway.
func refuseBrokenLinks(ctx context.Context, versionID uuid.UUID) error {
	reason, err := brokenLinks(ctx, versionID, linksStayGoodFor, launchBudget)
	if err != nil {
		return err
	}
	if reason != "" {
		return Invalid("links", reason)
	}

	return nil
}

func settleBrokenLinks(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) error {
	if campaign.SendsBrokenLinks {
		return nil
	}
	if !sendAnyway {
		return refuseBrokenLinks(ctx, campaign.TemplateVersionID)
	}
	if err := model.Update(ctx, campaign, db.Values{"sends_broken_links": true}); err != nil {
		return err
	}

	return auditBrokenLinks(ctx, campaign, user)
}

func auditBrokenLinks(ctx context.Context, campaign *models.Campaign, user *models.User) error {
	_, err := models.Audit{
		ActorType: models.ActorUser, ActorID: &user.ID, Action: "campaign.broken_links_accepted",
		WorkspaceID: &campaign.WorkspaceID, TargetType: "campaign", TargetID: campaign.ID.String(),
		Summary: map[string]any{"name": campaign.Name},
	}.Record(ctx)

	return err
}

func linkTags(tags *links.Tags) *db.JSON[links.Tags] {
	if tags == nil {
		return nil
	}
	stored := db.NewJSON(*tags)

	return &stored
}

func publicAppURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}

	return parsed.Scheme == "https" || IsLocalHost(parsed.Hostname())
}

// LaunchDraft schedules the draft, or starts it when it has no time set, once its sender can still send.
func LaunchDraft(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) error {
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		return Invalid("campaign", reason)
	}
	if err := settleBrokenLinks(ctx, campaign, user, sendAnyway); err != nil {
		return err
	}

	return LaunchCampaign(ctx, campaign, &sender)
}

// LaunchCampaign starts the campaign now, or holds it until its time comes.
func LaunchCampaign(ctx context.Context, campaign *models.Campaign, sender *models.Identity) error {
	if campaign.ScheduledAt != nil && campaign.ScheduledAt.After(date.Now(ctx)) {
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignScheduled}); err != nil {
			return err
		}
		if _, err := queue.DelayUntil(*campaign.ScheduledAt).Dispatch(ctx, LaunchScheduledCampaign{CampaignID: campaign.ID}); err != nil {
			return err
		}
		// One scheduled for sooner than that was checked just now.
		recheck := campaign.ScheduledAt.Add(-recheckBefore)
		if !recheck.After(date.Now(ctx)) {
			return nil
		}
		_, err := queue.DelayUntil(recheck).Dispatch(ctx, RecheckLinks{CampaignID: campaign.ID})

		return err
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

		// One insert-select, so a list of any size becomes recipients without loading it; the builder's InsertUsing
		// can't skip the rows a retried start already inserted.
		unengaged, err := unengagedSince(ctx)
		if err != nil {
			return 0, err
		}
		// Each mailbox provider's recipients are spread evenly through the send, instead of in list order, so
		// no provider takes a long burst. Contacts who stopped engaging are kept as skipped, so the campaign shows
		// who it left out.
		inserted, err := db.Exec(ctx, `
			insert into campaign_recipients
				(id, campaign_id, workspace_id, contact_id, email, status, last_error, next_attempt_at, created_at, updated_at)
			select gen_random_uuid(), ?, ?, contacts.id, contacts.email,
				case when unengaged then ? else ? end,
				case when unengaged then ? end,
				?::timestamptz - interval '1000 seconds'
					+ (row_number() over provider - 0.5) / count(*) over (partition by lower(split_part(contacts.email, '@', 2)))
						* interval '999 seconds',
				?, ?
			from (
				select contacts.*, ? and (contacts.last_engaged_at is null or contacts.last_engaged_at < ?)
					and (select count(*) from campaign_recipients past
					     where past.contact_id = contacts.id and past.status = ? and past.sent_at >= ?) >= ? as unengaged
				from list_members join contacts on contacts.id = list_members.contact_id
				where list_members.list_id = ? and list_members.status = ?
				  and contacts.status = ?
				  and not exists (select 1 from suppressions
				                  where suppressions.workspace_id = ? and suppressions.email = contacts.email)
			) contacts
			window provider as (partition by lower(split_part(contacts.email, '@', 2)) order by contacts.id)
			on conflict do nothing`,
			campaign.ID, campaign.WorkspaceID,
			models.RecipientSkipped, models.RecipientQueued, unengagedReason,
			now, now, now,
			campaign.SkipsUnengaged(), unengaged.since, models.RecipientSent, unengaged.since, unengaged.minSends,
			campaign.ListID, models.MemberSubscribed, models.ContactActive, campaign.WorkspaceID)
		if err != nil {
			return 0, err
		}
		total, err := inserted.RowsAffected()
		if err != nil {
			return 0, err
		}
		values := db.Values{"total": total}
		if total == 0 {
			values["status"] = models.CampaignCompleted
			values["completed_at"] = now
		}
		_, err = model.Query[models.Campaign]().WhereEq("id", campaign.ID).Update(ctx, values)

		return total, err
	})
	if err != nil || total < 0 {
		return err
	}

	if *campaign, err = model.Find[models.Campaign](ctx, campaign.ID); err != nil {
		return err
	}
	if err := campaign.Announce(ctx, events.CampaignStarted); err != nil {
		return err
	}
	if total > 0 {
		return dispatchCampaignFeed(ctx, campaign.ID)
	}

	return nil
}

const unengagedReason = "not engaged lately"

type unengagedRule struct {
	since    time.Time
	minSends int
}

// unengagedSince is who counts as unengaged: contacts sent at least minSends campaign emails since, who opened or
// clicked none of them. Mailing them anyway drags down the reputation everyone else's mail depends on.
func unengagedSince(ctx context.Context) (unengagedRule, error) {
	days, err := models.Policy[int](ctx, models.PolicyAudienceUnengagedDays)
	if err != nil {
		return unengagedRule{}, err
	}
	minSends, err := models.Policy[int](ctx, models.PolicyAudienceUnengagedMinSends)
	if err != nil {
		return unengagedRule{}, err
	}

	return unengagedRule{since: date.Now(ctx).AddDate(0, 0, -days), minSends: minSends}, nil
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
		if err := startScheduledCampaign(ctx, &due[i]); err != nil {
			return err
		}
	}

	return nil
}

func startScheduledCampaign(ctx context.Context, campaign *models.Campaign) error {
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil {
		return err
	}
	if reason != "" {
		slog.WarnContext(ctx, "scheduled campaign couldn't start", "campaign", campaign.ID, "reason", reason)
		return pauseBeforeStart(ctx, campaign, reason)
	}
	if !campaign.SendsBrokenLinks {
		if reason, err := brokenLinks(ctx, campaign.TemplateVersionID, 2*recheckBefore, jobBudget); err != nil {
			return err
		} else if reason != "" {
			return pauseBeforeStart(ctx, campaign, reason)
		}
	}

	return StartCampaign(ctx, campaign, &sender)
}

func pauseBeforeStart(ctx context.Context, campaign *models.Campaign, reason string) error {
	if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "pause_reason": reason}); err != nil {
		return err
	}

	return campaign.Announce(ctx, events.CampaignPaused)
}

// PauseCampaign stops sending until someone resumes it; queued recipients stay queued.
func PauseCampaign(ctx context.Context, campaign *models.Campaign, user *models.User) (bool, error) {
	if campaign.Status != models.CampaignSending && campaign.Status != models.CampaignScheduled {
		return false, nil
	}

	err := model.Update(ctx, campaign, db.Values{"status": models.CampaignPaused, "paused_by": user.ID, "pause_reason": nil})
	if err != nil {
		return false, err
	}

	return true, campaign.Announce(ctx, events.CampaignPaused)
}

// ResumeCampaign picks up where it stopped, after checking it can still send. One paused before it started
// launches afresh. A non-empty reason means it can't resume.
func ResumeCampaign(ctx context.Context, campaign *models.Campaign, user *models.User, sendAnyway bool) (string, error) {
	if campaign.Status != models.CampaignPaused {
		return "This campaign isn't paused.", nil
	}
	sender, reason, err := campaignReady(ctx, campaign)
	if err != nil || reason != "" {
		return reason, err
	}

	if campaign.StartedAt == nil {
		if err := settleBrokenLinks(ctx, campaign, user, sendAnyway); err != nil {
			return "", err
		}
		if err := model.Update(ctx, campaign, db.Values{"status": models.CampaignDraft}); err != nil {
			return "", err
		}
		return "", LaunchCampaign(ctx, campaign, &sender)
	}
	resumed := db.Values{"status": models.CampaignSending, "paused_by": nil, "pause_reason": nil}
	if campaign.HealthStop != nil {
		// The person saw why it stopped itself and chose to go on.
		resumed["health_stop"] = models.HealthStopOverridden
	}
	if err := model.Update(ctx, campaign, resumed); err != nil {
		return "", err
	}

	if err := models.FinishCampaignIfDone(ctx, campaign.ID); err != nil {
		return "", err
	}
	if updated, err := model.Find[models.Campaign](ctx, campaign.ID); err == nil && updated.Status == models.CampaignSending {
		if err := dispatchCampaignFeed(ctx, campaign.ID); err != nil {
			return "", err
		}
	}

	return "", nil
}

func dispatchCampaignFeed(ctx context.Context, campaignID uuid.UUID) error {
	makeJob := services.From(ctx).FeedCampaignJob
	if makeJob == nil {
		return nil
	}
	_, err := queue.Dispatch(ctx, makeJob(campaignID))

	return err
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

		return models.FinishCampaignIfDone(ctx, campaign.ID)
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
	return db.TransactionValue(ctx, func(ctx context.Context) (int64, error) {
		failed := recipientsOf(campaignID, models.RecipientFailed).Select("id")
		// The failed sends stay in the message log, no longer tied to the recipient, so a retry sends a new one.
		if _, err := model.Query[models.Message]().WhereIn("campaign_recipient_id", failed).Update(ctx, db.Values{"campaign_recipient_id": nil}); err != nil {
			return 0, err
		}

		return recipientsOf(campaignID, models.RecipientFailed).
			Update(ctx, db.Values{"status": status, "attempts": 0, "next_attempt_at": date.Now(ctx), "message_id": nil})
	})
}

func recipientsOf(campaignID uuid.UUID, status models.RecipientStatus) *model.Builder[models.CampaignRecipient] {
	return model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaignID).WhereEq("status", status)
}

func reloadAfterFinish(ctx context.Context, campaign *models.Campaign) error {
	if err := models.FinishCampaignIfDone(ctx, campaign.ID); err != nil {
		return err
	}
	reloaded, err := model.Find[models.Campaign](ctx, campaign.ID)
	*campaign = reloaded

	return err
}
