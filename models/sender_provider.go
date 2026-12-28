package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// Refusal is why a provider refused or delayed an email, when it wasn't about the address.
type Refusal string

const (
	RefusedIP             Refusal = "ip"
	RefusedAuthentication Refusal = "authentication"
	RefusedPace           Refusal = "pace"
	RefusedAsSpam         Refusal = "spam"
	// NeverSent is an email SES kept back because its own check says the address would bounce.
	NeverSent Refusal = "validation"
)

// PaceName is how fast a sender's campaigns grow at each provider while it builds a name there.
type PaceName string

const (
	ConservativePace PaceName = "conservative"
	ModeratePace     PaceName = "moderate"
	AggressivePace   PaceName = "aggressive"
	CustomPace       PaceName = "custom"
)

// Pace is how many emails a day a provider gets: Start at first, then Growth times more every Every days, up to Max
// when it's set.
type Pace struct {
	Start  int     `json:"start"`
	Growth float64 `json:"growth"`
	Every  int     `json:"every"`
	Max    int     `json:"max"`
	// Starts are the providers that start with another number than Start.
	Starts map[Provider]int `json:"starts,omitempty"`
}

// StartAt is how many emails the provider gets on the first day.
func (p Pace) StartAt(provider Provider) int {
	if start, own := p.Starts[provider]; own {
		return start
	}

	return p.Start
}

// PaceOf is the pace by that name, or the moderate one for a sender that never chose.
func PaceOf(ctx context.Context, name *PaceName, custom *db.JSON[Pace]) (Pace, error) {
	paces, err := Policy[map[PaceName]Pace](ctx, PolicyWarmupPaces)
	if err != nil {
		return Pace{}, err
	}
	switch {
	case name == nil:
		return paces[ModeratePace], nil
	case *name == CustomPace && custom != nil:
		return custom.V, nil
	}

	return paces[*name], nil
}

// SenderProvider is how a sender stands with one mailbox provider.
type SenderProvider struct {
	ID         uuid.UUID `json:"id"`
	IdentityID uuid.UUID `json:"identity_id"`
	Provider   Provider  `json:"provider"`
	// Rate is the share of a campaign's speed the provider gets, lowered while it delays mail.
	Rate          float64        `json:"rate" db:",default"`
	RateChangedAt *time.Time     `json:"rate_changed_at"`
	Health        ProviderHealth `json:"health" db:",default"`
	HealthReason  *string        `json:"health_reason"`
	HealthSince   *time.Time     `json:"health_since"`
	Stage         *RecoveryStage `json:"stage"`
	StageCap      int            `json:"stage_cap" db:",default"`
	UsualDay      int            `json:"usual_day" db:",default"`
	CleanDays     int            `json:"clean_days" db:",default"`
	SkipsHeld     bool           `json:"skips_held" db:",default"`
	RecoverySince *time.Time     `json:"recovery_since"`
	RecoveryBy    *uuid.UUID     `json:"recovery_by"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`

	Identity *Identity `json:"identity,omitzero" model:"belongs_to"`
}

type ProviderHealth string

const (
	Healthy      ProviderHealth = "healthy"
	PossibleSpam ProviderHealth = "possible_spam"
	LikelySpam   ProviderHealth = "likely_spam"
	Blocked      ProviderHealth = "blocked"
	TooLittle    ProviderHealth = "not_enough_data"
)

// RecoveryStage is how far a sender got in winning a provider back.
type RecoveryStage string

const (
	// StageProbing sends a handful a day to a provider that blocks the sender, to notice when it stops.
	StageProbing RecoveryStage = "probing"
	// StageReaders sends only to people who opened or clicked within a month.
	StageReaders RecoveryStage = "readers"
	// StageGrowing adds those of the last three months, and more people every few clean days.
	StageGrowing RecoveryStage = "growing"
)

// Reaches says whether the stage sends to people of the tier.
func (s RecoveryStage) Reaches(tier Tier) bool {
	if s == StageGrowing {
		return tier == TierA || tier == TierB
	}

	return tier == TierA
}

// DayCap is the most the provider gets today: what the pace allows after the busiest day of the last 30, or less while
// it is being won back.
func (s SenderProvider) DayCap(pace Pace, provider Provider, days []SenderDay, today date.Date) int {
	limit := pace.DayCap(provider, days, today)
	if s.Stage != nil {
		limit = min(limit, s.StageCap)
	}

	return limit
}

// SenderDay is what a sender sent a provider on one UTC day. OverCap is the part above the sender's own pace, sent by a
// faster campaign, which doesn't make the next day's allowance grow.
type SenderDay struct {
	IdentityID uuid.UUID `json:"-"`
	Provider   Provider  `json:"provider"`
	Day        date.Date `json:"day"`
	Sent       int       `json:"sent"`
	OverCap    int       `json:"over_cap"`
	// Bad is a day the provider pushed back, after which volume waits a day before it grows.
	Bad bool `json:"bad"`
}

// DayCap is the most the pace allows today, given the days so far. A provider that got nothing for 30 days starts over.
func (p Pace) DayCap(provider Provider, days []SenderDay, today date.Date) int {
	every := max(p.Every, 1)
	busiest, grown := 0, 0
	var last SenderDay
	for _, day := range days {
		if !day.Day.Before(today) || day.Day.Before(today.AddDays(-30)) {
			continue
		}
		counted := day.Sent - day.OverCap
		busiest = max(busiest, counted)
		if !day.Day.After(today.AddDays(-every)) {
			grown = max(grown, counted)
		}
		if last.Day.IsZero() || day.Day.After(last.Day) {
			last = day
		}
	}
	limit := max(p.StartAt(provider), busiest)
	if !last.Bad {
		limit = max(limit, int(float64(grown)*p.Growth))
	}
	if p.Max > 0 {
		limit = min(limit, p.Max)
	}

	return limit
}

// SenderDaysOf is what the sender sent each provider over the last 30 days and today.
func SenderDaysOf(ctx context.Context, identityID uuid.UUID) (map[Provider][]SenderDay, error) {
	rows, err := db.Table("sender_days").
		WhereEq("identity_id", identityID).
		Where("day", ">=", Today(ctx).AddDays(-30)).
		OrderBy("day").
		Get[SenderDay](ctx)
	days := map[Provider][]SenderDay{}
	for _, row := range rows {
		days[row.Provider] = append(days[row.Provider], row)
	}

	return days, err
}

// SentToday is what the days hold for today.
func SentToday(days []SenderDay, today date.Date) int {
	i := slices.IndexFunc(days, func(day SenderDay) bool { return day.Day == today })
	if i < 0 {
		return 0
	}

	return days[i].Sent
}

// Today is the UTC day warm-up counts in, wherever the workspace is.
func Today(ctx context.Context) date.Date { return date.Of(date.Now(ctx).UTC()) }

// CountSent adds to what the sender sent the provider today. A negative n takes back emails that didn't go out.
func CountSent(ctx context.Context, identityID uuid.UUID, provider Provider, n, overCap int) error {
	_, err := db.Table("sender_days").UpsertSet(ctx,
		[]db.Values{{"identity_id": identityID, "provider": provider, "day": Today(ctx), "sent": n, "over_cap": overCap}},
		[]string{"identity_id", "provider", "day"},
		db.Values{
			"sent":     db.Raw("greatest(sender_days.sent + ?, 0)", db.Excluded("sent")),
			"over_cap": db.Raw("greatest(sender_days.over_cap + ?, 0)", db.Excluded("over_cap")),
		},
	)

	return err
}

// ProvidersOf is how the sender stands with every provider it has a record for.
func ProvidersOf(ctx context.Context, identityID uuid.UUID) (map[Provider]SenderProvider, error) {
	rows, err := model.Query[SenderProvider]().WhereEq("identity_id", identityID).Get(ctx)
	standings := make(map[Provider]SenderProvider, len(rows))
	for _, row := range rows {
		standings[row.Provider] = row
	}

	return standings, err
}

// StandingWith is how the sender stands with the provider, healthy until something says otherwise.
func StandingWith(ctx context.Context, identityID uuid.UUID, provider Provider) (SenderProvider, error) {
	_, err := db.Table("sender_providers").InsertOrIgnore(ctx, db.Values{
		"id": uuid.NewV7(), "identity_id": identityID, "provider": provider, "created_at": date.Now(ctx), "updated_at": date.Now(ctx),
	})
	if err != nil {
		return SenderProvider{}, err
	}

	return model.Query[SenderProvider]().WhereEq("identity_id", identityID).WhereEq("provider", provider).First(ctx)
}

// ProviderPause is a provider a campaign stopped sending to, because its mail there bounced or was marked as spam.
type ProviderPause struct {
	CampaignID uuid.UUID  `json:"campaign_id"`
	Provider   Provider   `json:"provider"`
	Reason     string     `json:"reason"`
	PausedAt   time.Time  `json:"paused_at"`
	ResumedAt  *time.Time `json:"resumed_at"`
}
