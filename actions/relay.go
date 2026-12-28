package actions

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/dns"
	"app/events"
	"app/mailbox"
	"app/mailgun"
	"app/models"
)

// relayedFor is how long an app may keep adding people to a bulk email, and how long Sesame keeps what it said after.
const relayedFor = 7 * 24 * time.Hour

// Relay is part of a bulk email another app sends: the email, and some of the people it's for.
type Relay struct {
	// Key is what the app calls the whole email. Requests with the same key are one campaign.
	Key     string
	Content models.RelayedContent
	People  []RelayPerson
	SendAt  *time.Time
}

type RelayPerson struct {
	Email     string         `json:"email"`
	Vars      map[string]any `json:"vars"`
	Reference string         `json:"reference"`
}

// RelayCampaign sends another app's bulk email as a campaign, so warm-up, pacing and the automatic stop apply to it. A
// request sent twice adds nobody twice.
func RelayCampaign(ctx context.Context, workspace *models.Workspace, relay Relay) (models.Campaign, error) {
	from, err := bareEmailAddress(relay.Content.From)
	if err != nil {
		return models.Campaign{}, err
	}
	sender, err := findSendingIdentity(ctx, workspace, from, "")
	if err != nil {
		return models.Campaign{}, err
	}
	if reason, err := launchReady(ctx, workspace, &sender, from); err != nil {
		return models.Campaign{}, err
	} else if reason != "" {
		return models.Campaign{}, refuse(http.StatusBadRequest, "campaign", reason)
	}
	content, err := json.Marshal(relay.Content)
	if err != nil {
		return models.Campaign{}, err
	}
	payload := models.Payload{HTML: relay.Content.HTML, Text: relay.Content.Text}
	if err := validate(ctx, payload, content); err != nil {
		return models.Campaign{}, err
	}

	domains := make([]string, len(relay.People))
	for i, person := range relay.People {
		domains[i] = dns.DomainOf(person.Email)
	}
	slices.Sort(domains)
	if err := mailbox.Learn(ctx, slices.Compact(domains)...); err != nil {
		return models.Campaign{}, err
	}

	started := false
	campaign, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Campaign, error) {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended(?, 0))", workspace.ID.String()+relay.Key); err != nil {
			return models.Campaign{}, err
		}
		campaign, created, err := relayedCampaign(ctx, workspace, &sender, from, relay)
		if err != nil {
			return campaign, err
		}
		started = created && campaign.Status == models.CampaignSending

		return campaign, addPeople(ctx, &campaign, relay, content)
	})
	if err != nil {
		return campaign, err
	}
	if started {
		if err := campaign.Announce(ctx, events.CampaignStarted); err != nil {
			return campaign, err
		}
	}
	if campaign.Status == models.CampaignSending {
		return campaign, dispatchCampaignFeed(ctx, campaign.ID)
	}

	return campaign, nil
}

// relayedCampaign is the campaign the app's earlier requests started, or a new one.
func relayedCampaign(ctx context.Context, workspace *models.Workspace, sender *models.Identity, from string, relay Relay) (campaign models.Campaign, created bool, err error) {
	now := date.Now(ctx)
	campaign, err = model.Query[models.Campaign]().
		WhereEq("workspace_id", workspace.ID).
		WhereEq("relay_key", relay.Key).
		LockForNoKeyUpdate().
		First(ctx)
	switch {
	case err != nil && !db.IsNotFound(err):
		return campaign, false, err
	case err == nil && campaign.CreatedAt.After(now.Add(-relayedFor)):
		if campaign.Status == models.CampaignCancelled {
			return campaign, false, refuse(http.StatusConflict, "campaign", "Somebody cancelled “"+campaign.Name+"” in Sesame. Send it again as a new email.")
		}
		if campaign.Status == models.CampaignCompleted {
			err = model.Update(ctx, &campaign, db.Values{"status": models.CampaignSending, "completed_at": nil})
		}
		return campaign, false, err
	case err == nil:
		// The app reuses its names. What it sends today is another email.
		if err := model.Update(ctx, &campaign, db.Values{"relay_key": relay.Key + " " + campaign.ID.String()}); err != nil {
			return campaign, false, err
		}
	}

	campaign = models.Campaign{
		WorkspaceID: workspace.ID,
		Name:        cmp.Or(clip(mailgun.Person{}.Header(relay.Content.Subject), 255), "Email from "+from),
		Status:      models.CampaignSending,
		RelayKey:    &relay.Key,
		FromAddress: from,
		IdentityID:  &sender.ID,
		Region:      sender.Region,
		StartedAt:   &now,
	}
	if relay.SendAt != nil && relay.SendAt.After(now) {
		campaign.Status, campaign.StartedAt, campaign.ScheduledAt = models.CampaignScheduled, nil, relay.SendAt
	}
	if err := model.Create(ctx, &campaign); err != nil {
		return campaign, false, err
	}
	if campaign.ScheduledAt != nil {
		if _, err := queue.DelayUntil(*campaign.ScheduledAt).Dispatch(ctx, LaunchScheduledCampaign{CampaignID: campaign.ID}); err != nil {
			return campaign, false, err
		}
	}

	return campaign, true, nil
}

func addPeople(ctx context.Context, campaign *models.Campaign, relay Relay, content []byte) error {
	now := date.Now(ctx)
	digest := sha256.Sum256(content)
	email, _, err := model.FirstOrCreate[models.RelayedEmail](ctx,
		db.Values{"campaign_id": campaign.ID, "digest": hex.EncodeToString(digest[:])},
		db.Values{"content": db.NewJSON(relay.Content)})
	if err != nil {
		return err
	}
	people, err := json.Marshal(relay.People)
	if err != nil {
		return err
	}
	tier, tierArgs, err := models.TierSQL(ctx)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		insert into campaign_recipients
			(id, campaign_id, workspace_id, email, relayed_email_id, vars, reference, provider, tier, status, last_error,
			 next_attempt_at, created_at, updated_at)
		select gen_random_uuid(), ?, ?, people.email, ?, people.vars, nullif(people.reference, ''),
			coalesce(email_domains.provider, 'other'),
			coalesce((select `+tier+` from contacts where contacts.workspace_id = ? and contacts.email = people.email), 'C'),
			case when email_domains.has_mx is false then ? else ? end,
			case when email_domains.has_mx is false then ? end,
			?, ?, ?
		from jsonb_to_recordset(?::jsonb) as people (email text, vars jsonb, reference text)
		left join email_domains on email_domains.domain = split_part(people.email, '@', 2)
		on conflict do nothing`,
		slices.Concat([]any{campaign.ID, campaign.WorkspaceID, email.ID}, tierArgs, []any{campaign.WorkspaceID,
			models.RecipientSkipped, models.RecipientQueued, unreachableReason, now, now, now, string(people)})...)
	if err != nil {
		return err
	}
	total, err := model.Query[models.CampaignRecipient]().WhereEq("campaign_id", campaign.ID).Count(ctx)
	if err != nil {
		return err
	}

	return model.Update(ctx, campaign, db.Values{"total": total})
}

// ForgetRelayed removes what relayed emails said, and people's values in them, once nobody waits for them any more.
func ForgetRelayed(ctx context.Context) error {
	before := date.Now(ctx).Add(-relayedFor)
	done := db.Table("campaigns").WhereNotNull("relay_key").WhereLt("completed_at", before)
	_, err := db.Table("campaign_recipients").WhereNotNull("campaign_recipients.vars").UpdateFrom(ctx, done, ofCampaign("campaign_recipients"), db.Values{"vars": nil})
	if err != nil {
		return err
	}
	_, err = db.Table("relayed_emails").
		WhereRaw("(relayed_emails.content->>'html' is not null or relayed_emails.content->>'text' is not null)").
		UpdateFrom(ctx, done, ofCampaign("relayed_emails"), db.Values{
			"content": db.Raw(`relayed_emails.content || '{"html": null, "text": null, "files": null}'`),
		})

	return err
}

func ofCampaign(table string) func(q *db.Query) *db.Query {
	return func(q *db.Query) *db.Query { return q.WhereColumn("campaigns.id", "=", table+".campaign_id") }
}
