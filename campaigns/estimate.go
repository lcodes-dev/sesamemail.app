package campaigns

import (
	"context"
	"math"
	"slices"
	"time"

	"go.laravel.com/date"

	"app/models"
)

// estimateDays is how far ahead an estimate looks before it gives up on a finish.
const estimateDays = 120

// Estimate is when a campaign would reach everyone at a pace.
type Estimate struct {
	FinishesAt *time.Time `json:"finishes_at"`
	// Days is how many UTC days it sends on.
	Days int `json:"days"`
	// Reached are the providers it goes to, those with the most people first.
	Reached []Reached `json:"reached"`
}

// Reached is when everybody at a provider has the campaign.
type Reached struct {
	Provider models.Provider `json:"provider"`
	People   int             `json:"people"`
	// FirstDay is how many of the sender's campaign emails the provider may get on the day it starts.
	FirstDay int `json:"first_day"`
	// DoneBy is the UTC day the last of them get it, or nil when that's too far away to tell.
	DoneBy *date.Date `json:"done_by"`
}

// EstimateDelivery plays the warm-up forward day by day, without sending anything: how long the pace needs for this
// many people at each provider, from start on, at up to rate emails a second.
func EstimateDelivery(ctx context.Context, identity *models.Identity, pace models.Pace, people map[models.Provider]int, start time.Time, rate float64) (Estimate, error) {
	limited, err := models.Policy[bool](ctx, models.PolicyWarmupEnabled)
	if err != nil {
		return Estimate{}, err
	}
	history, err := models.SenderDaysOf(ctx, identity.ID)
	if err != nil {
		return Estimate{}, err
	}
	standings, err := models.ProvidersOf(ctx, identity.ID)
	if err != nil {
		return Estimate{}, err
	}
	first := date.Of(start.UTC())
	estimate := Estimate{Reached: []Reached{}}
	left, waiting := map[models.Provider]int{}, 0
	for _, provider := range models.Providers {
		if count := people[provider]; count > 0 {
			left[provider] = count
			waiting += count
			firstDay := standings[provider].DayCap(pace, provider, history[provider], first)
			estimate.Reached = append(estimate.Reached, Reached{Provider: provider, People: count, FirstDay: firstDay})
		}
	}
	slices.SortStableFunc(estimate.Reached, func(a, b Reached) int { return b.People - a.People })

	sentLastDay := 0
	for day := 0; waiting > 0 && day < estimateDays; day++ {
		today := first.AddDays(day)
		sentLastDay = 0
		for i := range estimate.Reached {
			provider := estimate.Reached[i].Provider
			if left[provider] == 0 {
				continue
			}
			sent := left[provider]
			if limited || standings[provider].Stage != nil {
				allowed := standings[provider].DayCap(pace, provider, history[provider], today) - models.SentToday(history[provider], today)
				sent = min(sent, max(allowed, 0))
			}
			history[provider] = adding(history[provider], today, sent)
			left[provider] -= sent
			waiting -= sent
			sentLastDay += sent
			if left[provider] == 0 {
				estimate.Reached[i].DoneBy = &today
			}
		}
		estimate.Days = day + 1
	}
	if waiting > 0 {
		return estimate, nil
	}
	finish := start
	if estimate.Days > 1 {
		finish = first.AddDays(estimate.Days - 1).In(time.UTC)
	}
	finish = finish.Add(time.Duration(math.Ceil(float64(sentLastDay)/max(rate, 1))) * time.Second)
	estimate.FinishesAt = &finish

	return estimate, nil
}

// adding is the days with sent more emails on today.
func adding(days []models.SenderDay, today date.Date, sent int) []models.SenderDay {
	for i := range days {
		if days[i].Day == today {
			days[i].Sent += sent
			return days
		}
	}

	return append(days, models.SenderDay{Day: today, Sent: sent})
}
