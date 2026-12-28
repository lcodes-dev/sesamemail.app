package contactlists

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/models"
)

// Feed is the site whose posts become the list's campaigns.
type Feed struct{}

type ConnectFeed struct {
	URL string `json:"url"`
	// TimeZone is the browser's, which digests go by.
	TimeZone string `json:"time_zone"`
}

func (f *ConnectFeed) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.URL, rule.Max(2048)),
		rule.Field(&f.TimeZone, rule.Required, rule.Func(func(_ context.Context, field validation.Field) error {
			if _, err := time.LoadLocation(field.String()); err != nil {
				return field.Fail("Sesame doesn’t know that time zone.")
			}

			return nil
		})),
	)
}

func (Feed) Store(r *web.Request) *web.Response {
	workspace, list, err := listFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ConnectFeed]()
	if err != nil {
		return web.Fail(err)
	}
	if connected, err := model.Query[models.Feed]().WhereEq("list_id", list.ID).Exists(r); err != nil {
		return web.Fail(err)
	} else if connected {
		return web.Back()
	}
	feed, err := actions.ConnectFeed(r, &workspace, &list, form.URL, form.TimeZone)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Connected to "+feed.Title+".")

	return web.Back()
}

type SaveFeed struct {
	Mode        models.FeedMode `json:"mode"`
	Weekday     int             `json:"weekday"`
	Hour        int             `json:"hour"`
	FromAddress string          `json:"from_address" transform:"lowercase"`
	SegmentID   *uuid.UUID      `json:"segment_id"`
	AutoSend    bool            `json:"auto_send"`
}

func (f *SaveFeed) Rules(r *web.Request) (validation.Rules, error) {
	workspace := access.Workspace(r)

	return validation.For(f,
		rule.Field(&f.Mode, rule.Required, rule.In(models.EveryPost, models.DailyDigest, models.WeeklyDigest)),
		rule.Field(&f.Weekday, rule.Between(0, 6)),
		rule.Field(&f.Hour, rule.Between(0, 23)),
		rule.Field(&f.FromAddress, rule.Required, rule.Email, rule.Max(254), models.VerifiedSender(&workspace)),
	), nil
}

func (Feed) Update(r *web.Request) *web.Response {
	list, feed, err := feedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[SaveFeed]()
	if err != nil {
		return web.Fail(err)
	}
	if form.SegmentID != nil {
		ours, err := model.Related[models.Segment](&list, "segments").WhereEq("id", *form.SegmentID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !ours {
			return web.Invalid("segment_id", "Pick one of the list's segments.")
		}
	}
	feed.Mode, feed.Weekday, feed.Hour = form.Mode, form.Weekday, form.Hour
	err = model.Update(r, &feed, db.Values{
		"mode": form.Mode, "weekday": form.Weekday, "hour": form.Hour, "from_address": form.FromAddress,
		"segment_id": form.SegmentID, "auto_send": form.AutoSend, "next_at": feed.Next(date.Now(r)),
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved.")

	return web.Back()
}

func (Feed) Destroy(r *web.Request) *web.Response {
	_, feed, err := feedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &feed); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Disconnected. Issues already made stay.")

	return web.Back()
}

// FeedDrafts make an issue from the newest posts without waiting for the feed's turn.
type FeedDrafts struct{}

func (FeedDrafts) Store(r *web.Request) *web.Response {
	_, feed, err := feedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	campaign, err := actions.TryFeed(r, &feed)
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("campaigns.show", "workspace", feed.Workspace, "campaign", &campaign)
}

func feedFromRoute(r *web.Request) (models.ContactList, models.Feed, error) {
	_, list, err := listFromRoute(r)
	if err != nil {
		return list, models.Feed{}, err
	}
	feed, err := model.Query[models.Feed]().With("workspace", "list").WhereEq("list_id", list.ID).First(r)

	return list, feed, err
}
