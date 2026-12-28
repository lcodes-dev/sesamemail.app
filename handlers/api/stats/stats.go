// Package stats counts what became of a workspace's email.
package stats

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/models"
)

type window struct {
	From    *date.Date        `json:"from"`
	To      *date.Date        `json:"to"`
	GroupBy models.StatsGroup `json:"group_by"`
	Stream  models.Stream     `json:"stream"`
}

func (f *window) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.GroupBy, rule.In(models.ByDay, models.ByCampaign, models.ByIdentity, models.ByProvider)),
		rule.Field(&f.Stream, rule.In(models.TransactionalStream, models.MarketingStream, models.ExternalStream)),
	)
}

// Index covers whole UTC days, the last 30 unless asked otherwise.
func Index(r *web.Request) *web.Response {
	form, err := r.Query[window]()
	if err != nil {
		return web.Fail(err)
	}
	// Reading a query is lenient, and a mistyped filter would quietly count everything.
	asked := r.URL.Query()
	for _, check := range []struct {
		name  string
		wrong bool
	}{
		{"from", form.From == nil},
		{"to", form.To == nil},
		{"group_by", form.GroupBy == ""},
		{"stream", form.Stream == ""},
	} {
		if check.wrong && asked.Get(check.name) != "" {
			return web.Invalid(check.name, "The "+check.name+" isn't one of the values it can have.")
		}
	}
	to := date.Of(date.Now(r).UTC())
	if form.To != nil {
		to = *form.To
	}
	from := to.AddDays(-29)
	if form.From != nil {
		from = *form.From
	}
	rows, err := models.DeliveryStatsOf(r, models.StatsQuery{
		WorkspaceID: access.Workspace(r).ID, From: from.In(time.UTC), To: to.AddDays(1).In(time.UTC), GroupBy: form.GroupBy, Stream: form.Stream,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"from": from, "to": to, "data": rows})
}
