package models

import (
	"context"
	"time"
	// Digests go by the owner's time zone, wherever the server runs.
	_ "time/tzdata"

	"go.laravel.com/db"
	"uuid"
)

// Feed turns what a site publishes into campaigns to a list.
type Feed struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	ListID      uuid.UUID `json:"list_id"`
	URL         string    `json:"url"`
	Title       string    `json:"title"`
	Mode        FeedMode  `json:"mode"`
	// Weekday, from 0 for Sunday, and Hour are when a digest is made, in TimeZone.
	Weekday     int        `json:"weekday"`
	Hour        int        `json:"hour"`
	TimeZone    string     `json:"time_zone"`
	FromAddress string     `json:"from_address"`
	SegmentID   *uuid.UUID `json:"segment_id"`
	// TemplateID is the Markdown email its issues are versions of.
	TemplateID *uuid.UUID `json:"template_id"`
	// AutoSend sends issues without anybody looking at them first.
	AutoSend bool       `json:"auto_send"`
	NextAt   time.Time  `json:"next_at"`
	ReadAt   *time.Time `json:"read_at"`
	// Problem is why the last try failed; Failures counts the tries since one worked.
	Problem   *string   `json:"problem"`
	Failures  int       `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Workspace *Workspace   `json:"workspace,omitzero" model:"belongs_to"`
	List      *ContactList `json:"list,omitzero" model:"belongs_to,foreign_key=list_id"`
}

type FeedMode string

const (
	EveryPost    FeedMode = "each"
	DailyDigest  FeedMode = "daily"
	WeeklyDigest FeedMode = "weekly"
)

// betweenLooks is a little under an hour, so a feed read at one hourly tick is due at the next.
const betweenLooks = 50 * time.Minute

// Next is when to read the feed after now: every hour for single posts, or at the digest's hour in its own time zone.
func (f *Feed) Next(now time.Time) time.Time {
	if f.Mode == EveryPost {
		return now.Add(betweenLooks)
	}
	zone, err := time.LoadLocation(f.TimeZone)
	if err != nil {
		zone = time.UTC
	}
	local := now.In(zone)
	for day := 0; ; day++ {
		at := time.Date(local.Year(), local.Month(), local.Day()+day, f.Hour, 0, 0, 0, zone)
		if at.After(now) && (f.Mode == DailyDigest || int(at.Weekday()) == f.Weekday) {
			return at
		}
	}
}

// Retry is when to read a feed again after it failed.
func (*Feed) Retry(now time.Time) time.Time { return now.Add(betweenLooks) }

type FeedItem struct {
	ID        int64     `json:"id"`
	FeedID    uuid.UUID `json:"feed_id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// SeenItems says which of the keys the feed had before.
func SeenItems(ctx context.Context, feedID uuid.UUID, keys []string) (map[string]bool, error) {
	seen := map[string]bool{}
	if len(keys) == 0 {
		return seen, nil
	}
	found, err := db.Table("feed_items").Where("feed_id", "=", feedID).WhereIn("key", keys).Pluck[string](ctx, "key")
	for _, key := range found {
		seen[key] = true
	}

	return seen, err
}
