// Package events takes what contacts do in the customer's own product.
package events

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/audience"
)

const largestProperties = 8 << 10

type TrackEvent struct {
	Email      string         `json:"email" transform:"lowercase"`
	Name       string         `json:"name"`
	Properties map[string]any `json:"properties"`
	Attributes map[string]any `json:"attributes"`
	OccurredAt *time.Time     `json:"occurred_at"`
}

func (f *TrackEvent) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)),
		rule.Field(&f.Name, rule.Required, rule.Regex(audience.EventName.String()).Message("Name events with up to 64 small letters, numbers and _ . : - only.")),
	)
}

// problem is what validation rules can't say about the event.
func (f *TrackEvent) problem(now time.Time) (field, message string) {
	if encoded, err := json.Marshal(f.Properties); err != nil || len(encoded) > largestProperties {
		return "properties", "Keep properties under 8 KB."
	}
	if f.OccurredAt != nil && f.OccurredAt.After(now.Add(time.Hour)) {
		return "occurred_at", "An event can't happen in the future."
	}

	return "", ""
}

func (f *TrackEvent) tracked() audience.Tracked {
	return audience.Tracked{
		Member: audience.NewMember{Email: f.Email, Attributes: f.Attributes},
		Name:   f.Name, Properties: f.Properties, OccurredAt: f.OccurredAt,
	}
}

type accepted struct {
	ID        uuid.UUID `json:"id"`
	ContactID uuid.UUID `json:"contact_id"`
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[TrackEvent]()
	if err != nil {
		return web.Fail(err)
	}
	if field, message := form.problem(date.Now(r)); field != "" {
		return web.Fail(actions.Invalid(field, message))
	}
	event, err := audience.Track(r, workspace.ID, form.tracked())
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(accepted{ID: event.ID, ContactID: event.ContactID}).WithStatus(http.StatusAccepted)
}

// Batches takes up to 100 events at once. Each is accepted or refused on its own.
type Batches struct{}

type TrackBatch struct {
	// Events are checked one by one, so a mistake in one doesn't refuse the others.
	Events []map[string]any `json:"events"`
}

func (f *TrackBatch) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Events, rule.Required, rule.Max(100)))
}

type refusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (Batches) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	form, err := r.Validate[TrackBatch]()
	if err != nil {
		return web.Fail(err)
	}
	results := make([]any, len(form.Events))
	for i, fields := range form.Events {
		item, message, err := read(r, fields)
		if err != nil {
			return web.Fail(err)
		}
		if message != "" {
			results[i] = map[string]any{"error": refusal{Code: "validation", Message: message}}
			continue
		}
		event, err := audience.Track(r, workspace.ID, item.tracked())
		if err != nil {
			return web.Fail(err)
		}
		results[i] = accepted{ID: event.ID, ContactID: event.ContactID}
	}

	return web.JSON(map[string]any{"data": results}).WithStatus(http.StatusAccepted)
}

// read is one event of a batch, or what's wrong with it.
func read(r *web.Request, fields map[string]any) (event TrackEvent, message string, err error) {
	encoded, err := json.Marshal(fields)
	if err != nil {
		return event, "", err
	}
	if err := json.Unmarshal(encoded, &event); err != nil {
		return event, "One of the fields has the wrong type: " + err.Error(), nil
	}
	event.Email = strings.ToLower(strings.TrimSpace(event.Email))
	problems, err := validation.Validate(r, &event)
	if err != nil {
		return event, "", err
	}
	for _, messages := range problems.All() {
		return event, messages[0], nil
	}
	_, message = event.problem(date.Now(r))

	return event, message, nil
}
