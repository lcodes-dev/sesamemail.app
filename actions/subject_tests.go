package actions

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/models"
)

const (
	maxSubjects = 3
	// People each version needs before a difference of 20 to 30% shows at 90% confidence.
	enoughForOpens  = 750
	enoughForClicks = 5000
	maxTestShare    = 50
	defaultTestTime = 4 * time.Hour
	// clearLead is the z-score of a lead that isn't luck, at 90% confidence.
	clearLead = 1.645
	// parked keeps people out of the feeder's reach until a winner is picked, without losing their place in line.
	parked = "interval '100 years'"
)

// NewSubjectTest is the subject lines to compare, the first of which goes out when none clearly wins.
type NewSubjectTest struct {
	Subjects []string `json:"subjects"`
	models.SubjectTest
}

// subjectsOf cleans up the subject lines, or says what's wrong with them. Fewer than two make no test.
func subjectsOf(test *NewSubjectTest) ([]string, error) {
	if test == nil {
		return nil, nil
	}
	subjects := []string{}
	for _, subject := range test.Subjects {
		if subject = strings.TrimSpace(subject); subject != "" && !slices.Contains(subjects, subject) {
			subjects = append(subjects, subject)
		}
	}
	switch {
	case len(subjects) < 2:
		return nil, Invalid("subject_test", "Write at least two different subject lines.")
	case len(subjects) > maxSubjects:
		return nil, Invalid("subject_test", "Compare up to three subject lines.")
	case slices.ContainsFunc(subjects, func(subject string) bool { return len(subject) > 998 }):
		return nil, Invalid("subject_test", "That subject line is too long.")
	case test.Share < 0 || test.Share > maxTestShare || test.Hours < 0 || test.Hours > 72:
		return nil, Invalid("subject_test", "Test on up to half of the people, for up to 3 days.")
	}
	for _, subject := range subjects {
		if _, err := compile(subject, false); err != nil {
			return nil, Invalid("subject_test", "“"+subject+"” doesn't work: "+err.Error())
		}
	}

	return subjects, nil
}

func addVariants(ctx context.Context, campaign *models.Campaign, subjects []string) error {
	for i, subject := range subjects {
		if err := model.Create(ctx, &models.CampaignVariant{CampaignID: campaign.ID, Position: i, Subject: subject}); err != nil {
			return err
		}
	}

	return nil
}

// assignVariants gives a random part of the recipients the versions in turn and parks the rest until one wins. With too
// few people for a clear answer everyone gets one of the versions, and the results are only shown.
func assignVariants(ctx context.Context, campaign *models.Campaign, now time.Time) error {
	if campaign.SubjectTest == nil {
		return nil
	}
	ids, err := model.Query[models.CampaignVariant]().WhereEq("campaign_id", campaign.ID).OrderBy("position").Pluck[uuid.UUID](ctx, "id")
	if err != nil || len(ids) < 2 {
		return err
	}
	people, err := recipientsOf(campaign.ID, models.RecipientQueued).Count(ctx)
	if err != nil {
		return err
	}
	testers := testSize(campaign.SubjectTest.V, int(people), len(ids))
	_, err = db.Exec(ctx, `
		with shuffled as (
			select id, row_number() over (order by md5(id::text)) - 1 as place
			from campaign_recipients where campaign_id = ? and status = ?
		)
		update campaign_recipients set
			variant_id = case when place < ? then (select id from campaign_variants
				where campaign_variants.campaign_id = campaign_recipients.campaign_id and position = place % ?) end,
			next_attempt_at = next_attempt_at + case when place < ? then interval '0' else `+parked+` end
		from shuffled where shuffled.id = campaign_recipients.id`,
		campaign.ID, models.RecipientQueued, testers, len(ids), testers)
	if err != nil || testers == int(people) {
		return err
	}
	ends := now.Add(testTime(campaign.SubjectTest.V))
	if err := model.Update(ctx, campaign, db.Values{"test_ends_at": ends}); err != nil {
		return err
	}
	_, err = queue.DelayUntil(ends).Dispatch(ctx, PickWinner{CampaignID: campaign.ID})

	return err
}

// testSize is how many people get the test: as few as give an answer, or everyone when half of them wouldn't.
func testSize(test models.SubjectTest, people, versions int) int {
	if test.Share > 0 {
		return max(people*test.Share/100, min(people, versions))
	}
	enough := enoughForOpens
	if test.By == models.ByClicks {
		enough = enoughForClicks
	}
	if needed := enough * versions; needed*100 <= people*maxTestShare {
		return needed
	}

	return people
}

func testTime(test models.SubjectTest) time.Duration {
	return cmp.Or(time.Duration(test.Hours)*time.Hour, defaultTestTime)
}

// PickWinner ends a campaign's subject test when its time is up.
type PickWinner struct {
	CampaignID uuid.UUID `json:"campaign_id"`
}

func (PickWinner) JobName() string { return "campaigns.pick_winner" }

func (PickWinner) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute}, Timeout: time.Minute}
}

func (j PickWinner) Handle(ctx context.Context) error {
	campaign, err := model.Find[models.Campaign](ctx, j.CampaignID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if !comparing(&campaign) || campaign.TestEndsAt.After(date.Now(ctx)) {
		return nil
	}
	results, err := models.VariantResultsOf(ctx, campaign.ID)
	if err != nil {
		return err
	}
	// Warm-up or a pause can hold part of the test back, and a winner picked before it's out would be a guess.
	if slices.ContainsFunc(results, func(result models.VariantResult) bool { return result.Waiting > 0 }) {
		later := date.Now(ctx).Add(time.Hour)
		if err := model.Update(ctx, &campaign, db.Values{"test_ends_at": later}); err != nil {
			return err
		}
		_, err := queue.DelayUntil(later).Dispatch(ctx, j)
		return err
	}
	_, err = SendWinner(ctx, &campaign, winnerOf(results, campaign.SubjectTest.V.By))

	return err
}

func comparing(campaign *models.Campaign) bool {
	live := campaign.Status == models.CampaignSending || campaign.Status == models.CampaignPaused

	return live && campaign.TestEndsAt != nil && campaign.WinnerVariantID == nil
}

// winnerOf is the version with the clearly highest rate, or the first one when the lead could be luck.
func winnerOf(results []models.VariantResult, measure models.TestMeasure) uuid.UUID {
	rate := func(result models.VariantResult) float64 {
		if result.Sent == 0 {
			return 0
		}
		return float64(result.Of(measure)) / float64(result.Sent)
	}
	ranked := slices.Clone(results)
	slices.SortStableFunc(ranked, func(a, b models.VariantResult) int { return cmp.Compare(rate(b), rate(a)) })
	best, next := ranked[0], ranked[1]
	if best.Sent == 0 || next.Sent == 0 {
		return results[0].ID
	}
	together := float64(best.Of(measure)+next.Of(measure)) / float64(best.Sent+next.Sent)
	spread := math.Sqrt(together * (1 - together) * (1/float64(best.Sent) + 1/float64(next.Sent)))
	if spread == 0 || (rate(best)-rate(next))/spread < clearLead {
		return results[0].ID
	}

	return best.ID
}

// SendWinner sends the version to everyone who was waiting. It reports false when the test is already over.
func SendWinner(ctx context.Context, campaign *models.Campaign, variantID uuid.UUID) (bool, error) {
	if !comparing(campaign) {
		return false, nil
	}
	won, err := db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		chosen, err := model.Query[models.Campaign]().WhereEq("id", campaign.ID).WhereNull("winner_variant_id").
			Update(ctx, db.Values{"winner_variant_id": variantID, "test_ends_at": date.Now(ctx)})
		if err != nil || chosen == 0 {
			return false, err
		}
		_, err = db.Exec(ctx, `
			update campaign_recipients set variant_id = ?, next_attempt_at = next_attempt_at - `+parked+`
			where campaign_id = ? and status = ? and variant_id is null`, variantID, campaign.ID, models.RecipientQueued)

		return true, err
	})
	if err != nil || !won {
		return won, err
	}
	campaign.WinnerVariantID = &variantID

	return true, dispatchCampaignFeed(ctx, campaign.ID)
}
