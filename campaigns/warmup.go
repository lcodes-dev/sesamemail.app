package campaigns

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// allowance is how much each mailbox provider may still get today from one campaign. Providers distrust a sender whose
// volume jumps, and each one judges by what it alone receives.
type allowance struct {
	limited   bool
	today     date.Date
	pace      models.Pace
	own       *models.Pace
	days      map[models.Provider][]models.SenderDay
	standings map[models.Provider]models.SenderProvider
	// mine is what this campaign sent each provider today, needed only when it has a pace of its own.
	mine   map[models.Provider]int
	paused map[models.Provider]bool
}

func allowanceOf(ctx context.Context, campaign *models.Campaign, identity *models.Identity) (allowance, error) {
	a := allowance{today: models.Today(ctx), paused: map[models.Provider]bool{}}
	paused, err := db.Table("provider_pauses").WhereEq("campaign_id", campaign.ID).WhereNull("resumed_at").Pluck[models.Provider](ctx, "provider")
	if err != nil {
		return a, err
	}
	for _, provider := range paused {
		a.paused[provider] = true
	}
	if a.standings, err = models.ProvidersOf(ctx, identity.ID); err != nil {
		return a, err
	}
	if a.limited, err = models.Policy[bool](ctx, models.PolicyWarmupEnabled); err != nil {
		return a, err
	}
	if a.pace, err = models.PaceOf(ctx, identity.Pace, identity.CustomPace); err != nil {
		return a, err
	}
	if a.days, err = models.SenderDaysOf(ctx, identity.ID); err != nil {
		return a, err
	}
	if campaign.Pace == nil {
		return a, nil
	}
	own, err := models.PaceOf(ctx, campaign.Pace, nil)
	if err != nil {
		return a, err
	}
	a.own = &own
	a.mine, err = sentTodayBy(ctx, campaign, a.today)

	return a, err
}

func sentTodayBy(ctx context.Context, campaign *models.Campaign, today date.Date) (map[models.Provider]int, error) {
	rows, err := db.Select[struct {
		Provider models.Provider
		Sent     int
	}](ctx, `
		select campaign_recipients.provider, count(*) as sent
		from campaign_recipients join messages on messages.id = campaign_recipients.message_id
		where campaign_recipients.campaign_id = ? and (messages.created_at at time zone 'UTC')::date = ?
		group by 1`, campaign.ID, today)
	sent := make(map[models.Provider]int, len(rows))
	for _, row := range rows {
		sent[row.Provider] = row.Sent
	}

	return sent, err
}

// left is how many more emails the provider may get today. A slower campaign leaves the rest of the sender's allowance
// to others; a faster one may go past it, counting everything the sender already sent there, so paces never add up.
func (a allowance) left(provider models.Provider) int {
	standing := a.standings[provider]
	switch {
	case a.paused[provider]:
		return 0
	case !a.limited && standing.Stage == nil:
		return math.MaxInt
	}
	sent := models.SentToday(a.days[provider], a.today)
	limit := a.senderCap(provider)
	if a.own == nil || standing.Stage != nil {
		return max(limit-sent, 0)
	}
	own := a.own.DayCap(provider, a.days[provider], a.today)
	if own <= limit {
		return max(min(limit-sent, own-a.mine[provider]), 0)
	}

	return max(own-sent, 0)
}

func (a allowance) senderCap(provider models.Provider) int {
	if !a.limited {
		return a.standings[provider].StageCap
	}

	return a.standings[provider].DayCap(a.pace, provider, a.days[provider], a.today)
}

// overCap is how many of n more emails go past the sender's own allowance.
func (a allowance) overCap(provider models.Provider, n int) int {
	if !a.limited {
		return 0
	}
	sent := models.SentToday(a.days[provider], a.today)

	return max(sent+n-max(a.senderCap(provider), sent), 0)
}

// forTick is how many emails each provider may get in a tick that sends up to n. A provider that delays mail gets only
// part of the speed; when that's less than one email it gets one now and then.
func (a allowance) forTick(n int) (open map[models.Provider]int, closed []models.Provider) {
	open = map[models.Provider]int{}
	for _, provider := range models.Providers {
		left := a.left(provider)
		if left == 0 {
			closed = append(closed, provider)
			continue
		}
		share := float64(n)
		if standing, known := a.standings[provider]; known {
			share *= standing.Rate
		}
		whole := math.Floor(share)
		if rand.Float64() < share-whole {
			whole++
		}
		open[provider] = min(int(whole), left)
	}

	return open, closed
}

// closedReason tells why the people left can't get the campaign yet, provider by provider.
func (a allowance) closedReason(waiting map[models.Provider]int) string {
	var parts []string
	for _, provider := range models.Providers {
		if waiting[provider] == 0 {
			continue
		}
		people := number(waiting[provider]) + " left"
		standing := a.standings[provider]
		switch {
		case a.paused[provider]:
			parts = append(parts, fmt.Sprintf("%s is paused for this campaign (%s).", Named(provider), people))
		case standing.Stage != nil && *standing.Stage == models.StageProbing:
			parts = append(parts, fmt.Sprintf("%s blocks mail from here for now (%s).", Named(provider), people))
		case standing.Stage != nil:
			parts = append(parts, fmt.Sprintf("%s is recovering, so the rest wait (%s).", Named(provider), people))
		default:
			parts = append(parts, fmt.Sprintf("%s is at today’s warm-up limit of %s (%s).", Named(provider), number(a.senderCap(provider)), people))
		}
	}

	return strings.Join(parts, " ")
}

var providerNames = map[models.Provider]string{
	models.Google: "Gmail", models.Microsoft: "Microsoft", models.Yahoo: "Yahoo", models.Apple: "iCloud", models.Libero: "Libero",
	models.GMX: "GMX", models.Orange: "Orange", models.LaPoste: "La Poste", models.TOnline: "T-Online", models.OtherProvider: "The other providers",
}

// Named is what people call the provider.
func Named(provider models.Provider) string { return providerNames[provider] }

func number(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}

	return digits
}

// waitingAt counts the people still to be sent the campaign, by provider.
func waitingAt(ctx context.Context, campaign *models.Campaign) (map[models.Provider]int, error) {
	rows, err := model.Related[models.CampaignRecipient](campaign, "recipients").
		Select("provider").
		SelectRaw("count(*) as waiting").
		WhereEq("status", models.RecipientQueued).
		Where("next_attempt_at", "<=", date.Now(ctx)).
		GroupBy("provider").
		Get[struct {
		Provider models.Provider
		Waiting  int
	}](ctx)
	waiting := make(map[models.Provider]int, len(rows))
	for _, row := range rows {
		waiting[row.Provider] = row.Waiting
	}

	return waiting, err
}

// outOfReach are the tiers each recovering provider doesn't get for now, as a SQL condition on campaign_recipients.
func (a allowance) outOfReach() (string, []any) {
	conditions, args := []string{}, []any{}
	for _, provider := range models.Providers {
		stage := a.standings[provider].Stage
		if stage == nil {
			continue
		}
		reached := slices.DeleteFunc([]models.Tier{models.TierA, models.TierB, models.TierC, models.TierD},
			func(tier models.Tier) bool { return !stage.Reaches(tier) })
		conditions = append(conditions, "(provider = ? and tier not in ("+strings.TrimSuffix(strings.Repeat("?, ", len(reached)), ", ")+"))")
		args = append(args, provider)
		for _, tier := range reached {
			args = append(args, tier)
		}
	}
	if len(conditions) == 0 {
		return "false", nil
	}

	return strings.Join(conditions, " or "), args
}
