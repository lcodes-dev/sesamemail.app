package campaigns

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"
	"uuid"

	"app/models"
	"app/notifications"
)

const (
	pacingWindow = 30 * time.Minute
	// pacingPause is how long a change of speed gets to show its effect before the next one.
	pacingPause = 10 * time.Minute
	// enoughToPace is how many emails in the window say something about how a provider takes them.
	enoughToPace = 50
	slowestRate  = 0.05
	// enoughComplaints keeps one person's click from pausing a provider: at 500 emails it would be 0.2%.
	enoughComplaints = 3
	enoughBlocks     = 3
)

// recentMail is how a provider took a sender's campaign mail lately.
type recentMail struct {
	Provider   models.Provider
	Sent       int
	Delayed    int
	Bounced    int
	Complained int
	Blocked    int
	LastBlock  *string
}

// recentMailOf counts what happened in [since, until) (or since onward when until is zero), for one sender or campaign.
func recentMailOf(ctx context.Context, column string, id uuid.UUID, since, until time.Time) ([]recentMail, error) {
	end, args := "", []any{id, since}
	if !until.IsZero() {
		end, args = " and email_events.occurred_at < ?", append(args, until)
	}

	return db.Select[recentMail](ctx, `
		select coalesce(email_events.provider, 'other') as provider,
		       count(*) filter (where event_type = 'send') as sent,
		       count(distinct ses_message_id) filter (where event_type = 'delivery_delay') as delayed,
		       count(*) filter (where event_type = 'bounce' and email_events.subtype = 'Permanent' and refusal is null) as bounced,
		       count(*) filter (where event_type = 'complaint') as complained,
		       count(distinct ses_message_id) filter (where refusal = 'ip') as blocked,
		       max(email_events.detail) filter (where refusal = 'ip') as last_block
		from email_events join campaigns on campaigns.id = email_events.campaign_id
		where `+column+` = ? and email_events.occurred_at >= ?`+end+`
		group by 1`, args...)
}

// adjustPacing looks once a minute at how each provider takes the sender's mail. One that delays it gets half the speed,
// and a little more every ten clean minutes. One that blocks the sender only gets a handful a day until it stops.
func adjustPacing(ctx context.Context, workspace *models.Workspace, identity *models.Identity) error {
	due, err := cache.Add(ctx, "pacing:"+identity.ID.String(), true, time.Minute)
	if err != nil || !due {
		return err
	}
	tooManyDelays, err := models.Policy[float64](ctx, models.PolicyPacingDelayRate)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	recent, err := recentMailOf(ctx, "campaigns.identity_id", identity.ID, now.Add(-pacingWindow), time.Time{})
	if err != nil {
		return err
	}
	for _, mail := range recent {
		if mail.Sent < enoughToPace {
			continue
		}
		standing, err := models.StandingWith(ctx, identity.ID, mail.Provider)
		if err != nil {
			return err
		}
		if mail.Blocked >= enoughBlocks && float64(mail.Blocked) >= tooManyDelays*float64(mail.Sent) {
			if err := markBlocked(ctx, workspace, identity, &standing, deref(mail.LastBlock)); err != nil {
				return err
			}
			continue
		}
		if err := changeRate(ctx, &standing, float64(mail.Delayed)/float64(mail.Sent) > tooManyDelays, now); err != nil {
			return err
		}
	}

	return nil
}

// CheckSender looks at how providers take a sender's mail after one of them refused it, since a campaign can be over by
// the time the refusals come back.
type CheckSender struct {
	IdentityID uuid.UUID `json:"identity_id"`
}

func (CheckSender) JobName() string { return "campaigns.check_sender" }

func (CheckSender) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute}, Unique: true}
}

func (j CheckSender) Handle(ctx context.Context) error {
	identity, err := model.Query[models.Identity]().With("workspace").WhereEq("id", j.IdentityID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}

	return adjustPacing(ctx, identity.Workspace, &identity)
}

func changeRate(ctx context.Context, standing *models.SenderProvider, delayed bool, now time.Time) error {
	if standing.RateChangedAt != nil && standing.RateChangedAt.After(now.Add(-pacingPause)) {
		return nil
	}
	rate := min(standing.Rate+0.1, 1)
	if delayed {
		rate = max(standing.Rate/2, slowestRate)
		if err := markBadDay(ctx, standing.IdentityID, standing.Provider, models.Today(ctx)); err != nil {
			return err
		}
	}
	if rate == standing.Rate {
		return nil
	}

	return model.Update(ctx, standing, db.Values{"rate": rate, "rate_changed_at": now})
}

func markBadDay(ctx context.Context, identityID uuid.UUID, provider models.Provider, day date.Date) error {
	_, err := db.Table("sender_days").WhereEq("identity_id", identityID).WhereEq("provider", provider).WhereEq("day", day).
		Update(ctx, db.Values{"bad": true})

	return err
}

// pauseBadProviders stops a campaign at the providers where its bounces or complaints spiked, and leaves it running at
// the others.
func pauseBadProviders(ctx context.Context, f *feeding) error {
	due, err := cache.Add(ctx, "pacing:"+f.campaign.ID.String(), true, time.Minute)
	if err != nil || !due {
		return err
	}
	minSent, err := models.Policy[int](ctx, models.PolicyPacingPauseMinSent)
	if err != nil || f.campaign.Sent < minSent {
		return err
	}
	bounceLimit, err := models.Policy[float64](ctx, models.PolicyPacingPauseBounceRate)
	if err != nil {
		return err
	}
	complaintLimit, err := models.Policy[float64](ctx, models.PolicyPacingPauseComplaintRate)
	if err != nil {
		return err
	}
	recent, err := recentMailOf(ctx, "campaigns.id", f.campaign.ID, *f.campaign.StartedAt, time.Time{})
	if err != nil {
		return err
	}
	for _, mail := range recent {
		sent := float64(mail.Sent)
		var reason string
		switch {
		case mail.Sent < minSent:
			continue
		case float64(mail.Bounced) > bounceLimit*sent:
			reason = fmt.Sprintf("%s of the emails there bounced (the limit is %s).", percent(float64(mail.Bounced)/sent), percent(bounceLimit))
		case mail.Complained >= enoughComplaints && float64(mail.Complained) > complaintLimit*sent:
			reason = fmt.Sprintf("%s of the people there marked it as spam (the limit is %s).", percent(float64(mail.Complained)/sent), percent(complaintLimit))
		default:
			continue
		}
		if err := pauseProvider(ctx, f, mail.Provider, reason); err != nil {
			return err
		}
	}

	return nil
}

// pauseProvider pauses it once: after a person resumed it, the same numbers don't pause it again.
func pauseProvider(ctx context.Context, f *feeding, provider models.Provider, reason string) error {
	added, err := db.Table("provider_pauses").InsertOrIgnore(ctx, db.Values{
		"campaign_id": f.campaign.ID, "provider": provider, "reason": reason, "paused_at": date.Now(ctx),
	})
	if err != nil || added == 0 {
		return err
	}
	page, err := urls.Route(ctx, "campaigns.show", "workspace", f.workspace.Slug, "campaign", f.campaign.ID)
	if err != nil {
		return err
	}

	return notifications.TellOwners(ctx, &f.workspace, notifications.Notice{
		Subject: f.campaign.Name + " is paused for " + Named(provider),
		Title:   "Paused for " + Named(provider),
		Body:    []string{reason, "It keeps going to everyone else. Check the list before you resume it there."},
		Action:  "Open campaign",
		URL:     page,
	})
}

// ResumeProvider sends the campaign to the provider again.
func ResumeProvider(ctx context.Context, campaign *models.Campaign, provider models.Provider) (bool, error) {
	resumed, err := db.Table("provider_pauses").WhereEq("campaign_id", campaign.ID).WhereEq("provider", provider).WhereNull("resumed_at").
		Update(ctx, db.Values{"resumed_at": date.Now(ctx)})

	return resumed > 0, err
}

func deref[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}

	return *value
}
