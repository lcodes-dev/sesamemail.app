// Package segments turns filters on contacts into SQL, and counts who they reach.
package segments

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"uuid"

	"app/models"
)

const (
	maxConditions = 30
	maxValues     = 200
)

// Invalid is a filter nobody could mean, in words for the person who made it.
type Invalid string

func (i Invalid) Error() string { return string(i) }

// sql is a piece of a query with the values of its placeholders. Only the pieces written in this file become text;
// everything a person typed is a value.
type sql struct {
	text string
	args []any
}

func (s sql) not() sql { return sql{"not coalesce(" + s.text + ", false)", s.args} }

type compiler struct {
	ctx        context.Context
	now        time.Time
	listID     uuid.UUID
	conditions int
}

// Compile is the filter as a condition on rows of `contacts`, for people on the given list.
func Compile(ctx context.Context, listID uuid.UUID, filter models.Filter) (string, []any, error) {
	c := &compiler{ctx: ctx, now: date.Now(ctx), listID: listID}
	compiled, err := c.group(filter, 0)

	return compiled.text, compiled.args, err
}

func (c *compiler) group(filter models.Filter, depth int) (sql, error) {
	if depth > 1 {
		return sql{}, Invalid("Groups can’t hold other groups.")
	}
	if len(filter.Conditions) == 0 {
		return sql{text: "true"}, nil
	}
	joined := " and "
	if filter.Match == models.MatchAny {
		joined = " or "
	}
	var parts []string
	var args []any
	for _, condition := range filter.Conditions {
		if c.conditions++; c.conditions > maxConditions {
			return sql{}, Invalid(fmt.Sprintf("Use up to %d conditions.", maxConditions))
		}
		var part sql
		var err error
		if condition.Group != nil {
			part, err = c.group(*condition.Group, depth+1)
		} else {
			part, err = c.condition(condition)
		}
		if err != nil {
			return sql{}, err
		}
		parts = append(parts, "("+part.text+")")
		args = append(args, part.args...)
	}

	return sql{strings.Join(parts, joined), args}, nil
}

func (c *compiler) condition(condition models.Condition) (sql, error) {
	switch condition.Field {
	case "email":
		return text(sql{text: "contacts.email"}, condition)
	case "name":
		return text(sql{text: "contacts.name"}, condition)
	case "domain":
		return text(sql{text: "contacts.domain"}, condition)
	case "provider":
		return text(sql{text: "coalesce((select provider from email_domains where email_domains.domain = contacts.domain), 'other')"}, condition)
	case "created_at":
		return c.moment(sql{text: "contacts.created_at"}, condition)
	case "subscribed_at":
		return c.moment(sql{"(select subscribed_at from list_members where list_members.contact_id = contacts.id and list_members.list_id = ?)",
			[]any{c.listID}}, condition)
	case "opened", "clicked", "replied", "engaged":
		return c.engagement(condition)
	case "tier":
		tier, args, err := models.TierSQL(c.ctx)
		if err != nil {
			return sql{}, err
		}
		return text(sql{tier, args}, condition)
	case "campaign":
		return c.campaign(condition)
	case "list":
		return c.otherList(condition)
	}
	if key, ok := strings.CutPrefix(condition.Field, "attribute."); ok && key != "" {
		return attribute(key, condition)
	}

	if name, ok := strings.CutPrefix(condition.Field, "event."); ok && name != "" {
		return c.event(name, condition)
	}

	return sql{}, Invalid("Pick what to filter by.")
}

// text compares words without minding their case.
func text(column sql, condition models.Condition) (sql, error) {
	with := func(format string, values ...any) sql {
		return sql{strings.ReplaceAll(format, "@", column.text), append(slices.Clone(column.args), values...)}
	}
	if condition.Op == "in" || condition.Op == "not_in" {
		values, err := list(condition.Value)
		if err != nil {
			return sql{}, err
		}
		for i := range values {
			values[i] = strings.ToLower(values[i].(string))
		}
		found := with("lower(@) in (?"+strings.Repeat(", ?", len(values)-1)+")", values...)
		if condition.Op == "not_in" {
			found = found.not()
		}
		return found, nil
	}
	switch condition.Op {
	case "exists":
		return with("coalesce(@, '') <> ''"), nil
	case "not_exists":
		return with("coalesce(@, '') = ''"), nil
	}
	value, err := word(condition.Value)
	if err != nil {
		return sql{}, err
	}
	value = strings.ToLower(value)
	switch condition.Op {
	case "is":
		return with("lower(@) = ?", value), nil
	case "is_not":
		return with("lower(@) = ?", value).not(), nil
	case "contains":
		return with("lower(@) like ?", "%"+models.LikePattern(value)+"%"), nil
	case "not_contains":
		return with("lower(@) like ?", "%"+models.LikePattern(value)+"%").not(), nil
	case "starts_with":
		return with("lower(@) like ?", models.LikePattern(value)+"%"), nil
	case "ends_with":
		return with("lower(@) like ?", "%"+models.LikePattern(value)), nil
	}

	return sql{}, Invalid("Pick how to compare.")
}

func attribute(key string, condition models.Condition) (sql, error) {
	column := sql{"(contacts.attributes ->> ?)", []any{key}}
	switch condition.Op {
	case "more_than", "less_than":
		value, err := number(condition.Value)
		if err != nil {
			return sql{}, err
		}
		sign := map[string]string{"more_than": ">", "less_than": "<"}[condition.Op]
		return sql{`case when contacts.attributes ->> ? ~ '^-?[0-9]+(\.[0-9]+)?$' then (contacts.attributes ->> ?)::numeric ` + sign + ` ?::numeric else false end`,
			[]any{key, key, strconv.FormatFloat(value, 'f', -1, 64)}}, nil
	case "before", "after":
		value, err := day(condition.Value)
		if err != nil {
			return sql{}, err
		}
		sign := map[string]string{"after": ">", "before": "<"}[condition.Op]
		// Dates written year first sort as text, whatever follows the day.
		return sql{`contacts.attributes ->> ? ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}' and left(contacts.attributes ->> ?, 10) ` + sign + ` ?`,
			[]any{key, key, value.Format(time.DateOnly)}}, nil
	}

	return text(column, condition)
}

func (c *compiler) moment(column sql, condition models.Condition) (sql, error) {
	with := func(sign string, at time.Time) sql {
		return sql{column.text + " " + sign + " ?", append(slices.Clone(column.args), at)}
	}
	switch condition.Op {
	case "within_days", "not_within_days":
		since, err := c.daysAgo(condition.Value)
		if err != nil {
			return sql{}, err
		}
		if condition.Op == "not_within_days" {
			return with(">=", since).not(), nil
		}
		return with(">=", since), nil
	case "before", "after":
		at, err := day(condition.Value)
		if err != nil {
			return sql{}, err
		}
		if condition.Op == "after" {
			return with(">=", at.AddDate(0, 0, 1)), nil
		}
		return with("<", at), nil
	}

	return sql{}, Invalid("Pick how to compare.")
}

// engagement reads when the contact last did something. Someone who never did it isn't within any number of days.
func (c *compiler) engagement(condition models.Condition) (sql, error) {
	column := map[string]string{
		"opened": "last_open_at", "clicked": "last_click_at", "replied": "last_reply_at", "engaged": "last_engaged_at",
	}[condition.Field]
	last := sql{text: "(select " + column + " from contact_engagement where contact_engagement.contact_id = contacts.id)"}
	switch condition.Op {
	case "ever":
		return sql{text: last.text + " is not null"}, nil
	case "never":
		return sql{text: last.text + " is null"}, nil
	}

	return c.moment(last, condition)
}

// event reads what the customer's own product reported about the contact.
func (c *compiler) event(name string, condition models.Condition) (sql, error) {
	happened := sql{"(select max(occurred_at) from contact_events where contact_events.contact_id = contacts.id and contact_events.name = ?)", []any{name}}
	switch condition.Op {
	case "ever":
		return sql{happened.text + " is not null", happened.args}, nil
	case "never":
		return sql{happened.text + " is null", happened.args}, nil
	}

	return c.moment(happened, condition)
}

func (c *compiler) campaign(condition models.Condition) (sql, error) {
	id, err := identifier(condition.Value, "Pick a campaign.")
	if err != nil {
		return sql{}, err
	}
	received := sql{`exists (select 1 from campaign_recipients where campaign_recipients.contact_id = contacts.id
		and campaign_recipients.campaign_id = ? and campaign_recipients.status = ?)`, []any{id, models.RecipientSent}}
	did := func(kind models.EventType) sql {
		return sql{`exists (select 1 from campaign_recipients
			join email_events on email_events.campaign_recipient_id = campaign_recipients.id
			where campaign_recipients.contact_id = contacts.id and campaign_recipients.campaign_id = ?
			and email_events.event_type = ? and not email_events.machine)`, []any{id, kind}}
	}
	but := func(kind models.EventType) sql {
		missing := did(kind).not()
		return sql{received.text + " and " + missing.text, append(slices.Clone(received.args), missing.args...)}
	}
	switch condition.Op {
	case "received":
		return received, nil
	case "not_received":
		return received.not(), nil
	case "opened":
		return did(models.OpenEvent), nil
	case "not_opened":
		return but(models.OpenEvent), nil
	case "clicked":
		return did(models.ClickEvent), nil
	case "not_clicked":
		return but(models.ClickEvent), nil
	}

	return sql{}, Invalid("Pick what they did with the campaign.")
}

func (c *compiler) otherList(condition models.Condition) (sql, error) {
	id, err := identifier(condition.Value, "Pick a list.")
	if err != nil {
		return sql{}, err
	}
	member := sql{`exists (select 1 from list_members where list_members.contact_id = contacts.id
		and list_members.list_id = ? and list_members.status = ?)`, []any{id, models.MemberSubscribed}}
	switch condition.Op {
	case "is":
		return member, nil
	case "is_not":
		return member.not(), nil
	}

	return sql{}, Invalid("Pick how to compare.")
}

func (c *compiler) daysAgo(value any) (time.Time, error) {
	days, err := number(value)
	if err != nil || days < 1 || days > 3650 {
		return time.Time{}, Invalid("Enter a number of days.")
	}

	return c.now.AddDate(0, 0, -int(days)), nil
}

func word(value any) (string, error) {
	var typed string
	switch value := value.(type) {
	case string:
		typed = strings.TrimSpace(value)
	case float64:
		typed = strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		typed = strconv.FormatBool(value)
	}
	if typed == "" || len(typed) > 500 {
		return "", Invalid("Enter something to compare with.")
	}

	return typed, nil
}

func list(value any) ([]any, error) {
	items, ok := value.([]any)
	if !ok {
		// One value reads as a list of what's between its commas.
		typed, err := word(value)
		if err != nil {
			return nil, err
		}
		for item := range strings.SplitSeq(typed, ",") {
			items = append(items, item)
		}
	}
	values := make([]any, 0, len(items))
	for _, item := range items {
		if typed, err := word(item); err == nil {
			values = append(values, typed)
		}
	}
	if len(values) == 0 || len(values) > maxValues {
		return nil, Invalid(fmt.Sprintf("Pick between 1 and %d values.", maxValues))
	}

	return values, nil
}

func number(value any) (float64, error) {
	switch value := value.(type) {
	case float64:
		if !math.IsNaN(value) && !math.IsInf(value, 0) {
			return value, nil
		}
	case int:
		return float64(value), nil
	case string:
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			return parsed, nil
		}
	}

	return 0, Invalid("Enter a number.")
}

func day(value any) (time.Time, error) {
	typed, _ := value.(string)
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(typed))
	if err != nil {
		return parsed, Invalid("Pick a day.")
	}

	return parsed, nil
}

func identifier(value any, missing string) (uuid.UUID, error) {
	typed, _ := value.(string)
	id, err := uuid.Parse(typed)
	if err != nil {
		return id, Invalid(missing)
	}

	return id, nil
}
