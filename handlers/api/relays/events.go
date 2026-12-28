package relays

import (
	"math"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/access"
	"app/mailgun"
)

// largestPage is as many events as Mailgun gives at once.
const largestPage = 300

type Events struct{}

type eventPage struct {
	Items  []mailgun.Event   `json:"items"`
	Paging map[string]string `json:"paging"`
}

// Index answers from the token in the path when there is one: it carries the first page's filters.
func (Events) Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	query, err := mailgun.QueryOf(r.PathValue("page"))
	if r.PathValue("page") == "" {
		query, err = queryOf(r, r.URL.Query())
	} else if err != nil {
		err = invalid("This page address isn't one Sesame gave. Start again from the first page.")
	}
	if err != nil {
		return web.Fail(err)
	}
	items, err := mailgun.Events(r, workspace.ID, domainOf(r), query)
	if err != nil {
		return web.Fail(err)
	}
	address := urls.To(r, "/v3/"+domainOf(r)+"/events/")
	first := query
	first.AfterAt = time.Time{}
	next := query
	if len(items) > 0 {
		next.AfterAt, next.AfterID = items[len(items)-1].At()
	}

	return web.JSON(eventPage{Items: items, Paging: map[string]string{
		"first": address + first.Token(), "previous": address + first.Token(),
		"next": address + next.Token(), "last": address + next.Token(),
	}})
}

func queryOf(r *web.Request, given url.Values) (mailgun.Query, error) {
	now := date.Now(r)
	query := mailgun.Query{
		Events: either(given.Get("event"), " OR "), Tags: either(given.Get("tags"), " AND "),
		Recipient: strings.ToLower(given.Get("recipient")), Limit: 100, End: now,
	}
	begin, err := moment("begin", given.Get("begin"), time.Unix(0, 0))
	if err != nil {
		return query, err
	}
	if query.End, err = moment("end", given.Get("end"), now); err != nil {
		return query, err
	}
	query.Begin, query.Ascending = begin, isYes(given.Get("ascending")) || given.Get("ascending") == "" && given.Get("begin") != ""
	if query.End.Before(query.Begin) {
		// Mailgun reads a range given backwards as newest first.
		query.Begin, query.End, query.Ascending = query.End, query.Begin, false
	}
	if limit, err := strconv.Atoi(given.Get("limit")); err == nil && limit > 0 {
		query.Limit = min(limit, largestPage)
	}

	return query, nil
}

func either(value, separator string) []string {
	parts := []string{}
	for part := range strings.SplitSeq(value, separator) {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}

	return parts
}

// moment reads a time given in seconds since 1970, with decimals or without, or as emails write dates.
func moment(name, value string, otherwise time.Time) (time.Time, error) {
	if value == "" {
		return otherwise, nil
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		return time.UnixMilli(int64(math.Round(seconds * 1000))), nil
	}
	at, err := mail.ParseDate(value)
	if err != nil {
		return at, invalid("“" + name + "” needs a time in seconds since 1970, or a date such as “Fri, 25 Oct 2030 23:10:10 +0000”.")
	}

	return at, nil
}
