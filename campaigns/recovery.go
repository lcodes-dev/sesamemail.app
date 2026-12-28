package campaigns

import (
	"context"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"uuid"

	"app/events"
	"app/models"
	"app/notifications"
)

const (
	cleanDelayRate     = 0.05
	cleanComplaintRate = 0.001
	readersDays        = 3
	growingDays        = 2
	recoveryGrowth     = 1.5
)

// StartRecovery wins a provider back: only people who opened or clicked lately get campaigns there at first, then more
// every few clean days. With skipHeld the others miss campaigns meanwhile, instead of getting them later.
func StartRecovery(ctx context.Context, identity *models.Identity, provider models.Provider, user *models.User, skipHeld bool) error {
	standing, err := models.StandingWith(ctx, identity.ID, provider)
	if err != nil {
		return err
	}
	usual, err := usualDay(ctx, identity.ID, provider)
	if err != nil {
		return err
	}
	first, err := firstRecoveryDay(ctx, usual)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, &standing, db.Values{
			"stage": models.StageReaders, "stage_cap": first, "usual_day": usual, "clean_days": 0, "skips_held": skipHeld,
			"recovery_since": date.Now(ctx), "recovery_by": user.ID,
		})
		if err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType: models.ActorUser, ActorID: &user.ID, Action: "sender.recovery_started", WorkspaceID: &identity.WorkspaceID,
			TargetType: "identity", TargetID: identity.ID.String(), Summary: map[string]any{"name": identity.Name, "provider": provider},
		}.Record(ctx)

		return err
	})
}

// EndRecovery puts the provider back on the sender's usual pace.
func EndRecovery(ctx context.Context, identity *models.Identity, provider models.Provider) error {
	standing, err := models.StandingWith(ctx, identity.ID, provider)
	if err != nil {
		return err
	}

	return changeHealth(ctx, identity, &standing, models.Healthy, "", db.Values{"stage": nil, "stage_cap": 0, "clean_days": 0, "recovery_since": nil})
}

// usualDay is the busiest day the provider got in the last 30.
func usualDay(ctx context.Context, identityID uuid.UUID, provider models.Provider) (int, error) {
	days, err := models.SenderDaysOf(ctx, identityID)
	busiest := 0
	for _, day := range days[provider] {
		busiest = max(busiest, day.Sent)
	}

	return busiest, err
}

func firstRecoveryDay(ctx context.Context, usual int) (int, error) {
	share, err := models.Policy[float64](ctx, models.PolicyRecoveryFirstShare)
	if err != nil {
		return 0, err
	}
	least, err := models.Policy[int](ctx, models.PolicyRecoveryMinPerDay)

	return max(int(float64(usual)*share), least), err
}

// markBlocked cuts the provider down to a few emails a day, since more would only be refused too.
func markBlocked(ctx context.Context, workspace *models.Workspace, identity *models.Identity, standing *models.SenderProvider, reply string) error {
	if standing.Stage != nil && *standing.Stage == models.StageProbing {
		return nil
	}
	probes, err := models.Policy[int](ctx, models.PolicyRecoveryProbePerDay)
	if err != nil {
		return err
	}
	usual := standing.UsualDay
	if standing.Stage == nil {
		if usual, err = usualDay(ctx, identity.ID, standing.Provider); err != nil {
			return err
		}
	}
	if err := markBadDay(ctx, identity.ID, standing.Provider, models.Today(ctx)); err != nil {
		return err
	}
	err = changeHealth(ctx, identity, standing, models.Blocked, reply, db.Values{
		"stage": models.StageProbing, "stage_cap": probes, "usual_day": usual, "clean_days": 0, "recovery_since": date.Now(ctx),
	})
	if err != nil {
		return err
	}
	page, err := urls.Route(ctx, "deliverability.show", "workspace", workspace.Slug)
	if err != nil {
		return err
	}
	lines := []string{"Campaigns to " + Named(standing.Provider) + " addresses wait for now. Everyone else still gets them, and so does account email."}
	region, err := model.Find[models.ConnectionRegion](ctx, identity.ConnectionRegionID)
	if err != nil {
		return err
	}
	if region.DedicatedPool == nil {
		lines = append(lines, "The block is on a server Amazon shares between senders, so there’s nothing you need to do. Sesame tries a few emails a day and starts again when they get through.")
	} else {
		lines = append(lines, "The block may be on one of your dedicated IPs, and getting it lifted is up to you. The provider said: "+reply)
		if standing.Provider == models.Microsoft {
			lines = append(lines, "Ask Microsoft at https://olcsupport.office.com with the IP and that text. If an automatic answer says it isn’t blocked, reply to it: a person reads replies.")
		}
	}

	return notifications.TellOwners(ctx, workspace, notifications.Notice{
		Subject: Named(standing.Provider) + " blocks mail from " + identity.Name, Title: "Mail is blocked", Body: lines, Action: "Open deliverability", URL: page,
	})
}

// changeHealth records how the sender stands with the provider and tells the customer's systems when that changed.
func changeHealth(ctx context.Context, identity *models.Identity, standing *models.SenderProvider, health models.ProviderHealth, reason string, also db.Values) error {
	changed := standing.Health != health
	values := db.Values{"health": health, "health_reason": models.OptionalString(reason)}
	if changed {
		values["health_since"] = date.Now(ctx)
	}
	for column, value := range also {
		values[column] = value
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, standing, values); err != nil || !changed {
			return err
		}

		return event.Dispatch(ctx, events.Activity{
			WorkspaceID: identity.WorkspaceID, Type: events.ProviderStatusChange, OccurredAt: date.Now(ctx),
			Data: map[string]any{"sender": identity.Name, "provider": standing.Provider, "status": health, "reason": models.OptionalString(reason)},
		})
	})
}

// AdvanceRecoveries judges yesterday once a day for every provider being won back. A clean day moves it forward, a bad
// one a step back, and a day without mail changes nothing.
func AdvanceRecoveries(ctx context.Context) error {
	recovering, err := model.Query[models.SenderProvider]().With("identity").WhereNotNull("stage").Get(ctx)
	if err != nil {
		return err
	}
	yesterday := models.Today(ctx).AddDays(-1)
	for i := range recovering {
		if err := advance(ctx, &recovering[i], yesterday); err != nil {
			return err
		}
	}

	return nil
}

func advance(ctx context.Context, standing *models.SenderProvider, day date.Date) error {
	mail, err := mailOn(ctx, standing, day)
	if err != nil || mail.Sent == 0 {
		return err
	}
	sent := float64(mail.Sent)
	clean := mail.Blocked == 0 && float64(mail.Delayed) < cleanDelayRate*sent && float64(mail.Complained) < cleanComplaintRate*max(sent, 1000)
	first, err := firstRecoveryDay(ctx, standing.UsualDay)
	if err != nil {
		return err
	}
	stage := *standing.Stage
	switch {
	case !clean && stage == models.StageGrowing && standing.StageCap > first:
		return model.Update(ctx, standing, db.Values{"clean_days": 0, "stage_cap": max(int(float64(standing.StageCap)/recoveryGrowth), first)})
	case !clean && stage == models.StageGrowing:
		return model.Update(ctx, standing, db.Values{"clean_days": 0, "stage": models.StageReaders})
	case !clean:
		return model.Update(ctx, standing, db.Values{"clean_days": 0})
	case stage == models.StageProbing:
		return changeHealth(ctx, standing.Identity, standing, models.Healthy, "", db.Values{"stage": models.StageReaders, "stage_cap": first, "clean_days": 0})
	}
	days := standing.CleanDays + 1
	switch {
	case stage == models.StageReaders && days >= readersDays:
		return model.Update(ctx, standing, db.Values{"stage": models.StageGrowing, "clean_days": 0})
	case stage == models.StageGrowing && days >= growingDays:
		grown := int(math.Ceil(float64(standing.StageCap) * recoveryGrowth))
		if grown >= standing.UsualDay {
			return EndRecovery(ctx, standing.Identity, standing.Provider)
		}
		return model.Update(ctx, standing, db.Values{"stage_cap": grown, "clean_days": 0})
	}

	return model.Update(ctx, standing, db.Values{"clean_days": days})
}

func mailOn(ctx context.Context, standing *models.SenderProvider, day date.Date) (recentMail, error) {
	since := day.In(time.UTC)
	rows, err := recentMailOf(ctx, "email_events.occurred_at < '"+day.AddDays(1).String()+"T00:00:00Z' and campaigns.identity_id", standing.IdentityID, since)
	for _, row := range rows {
		if row.Provider == standing.Provider {
			return row, err
		}
	}

	return recentMail{}, err
}
