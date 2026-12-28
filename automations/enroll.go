package automations

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"uuid"

	"app/events"
	"app/models"
)

// React starts, moves on and ends people's way through automations when something happens to them. It runs in the
// transaction that made it happen.
func React(ctx context.Context, activity events.Activity) error {
	if activity.ContactID == nil {
		return nil
	}
	switch activity.Type {
	case events.ContactTracked:
		name, _ := activity.Data["name"].(string)
		properties, _ := activity.Data["properties"].(map[string]any)
		return tracked(ctx, activity.WorkspaceID, *activity.ContactID, name, properties)
	case events.ContactSubscribed, events.ContactConfirmed:
		listID, _ := activity.Data["list_id"].(uuid.UUID)
		return start(ctx, activity.WorkspaceID, *activity.ContactID, nil, func(automation *models.Automation, trigger models.Trigger) bool {
			return trigger.Type == models.OnJoined && automation.ListID != nil && *automation.ListID == listID
		})
	case events.ContactUnsubscribed:
		ofList := db.Table("automations").WhereEq("kind", models.MarketingAutomation).WhereEq("list_id", activity.Data["list_id"])
		_, err := enrolled(*activity.ContactID).UpdateFrom(ctx, ofList, func(q *db.Query) *db.Query {
			return q.WhereColumn("automations.id", "=", "enrollments.automation_id")
		}, left(ctx, "unsubscribed"))

		return err
	case events.EmailOpened, events.EmailClicked:
		return read(ctx, *activity.ContactID, activity.Data)
	}

	return nil
}

// aReader is what people wait for at a choice about their last email. No tracked event has a space in its name.
const aReader = "a reader"

// read moves on people whose choice waits for them to open or click the email.
func read(ctx context.Context, contactID uuid.UUID, email map[string]any) error {
	messageID, _ := email["message_id"].(*uuid.UUID)
	if machine, _ := email["machine"].(bool); machine || messageID == nil {
		return nil
	}
	waiting, err := model.Query[models.Enrollment]().WhereEq("contact_id", contactID).WhereEq("status", models.Enrolled).
		WhereEq("waiting_for", aReader).
		WhereRaw("exists (select 1 from enrollment_steps where enrollment_id = enrollments.id and message_id = ?)", *messageID).
		LockForNoKeyUpdate().Get(ctx)
	if err != nil {
		return err
	}
	for i := range waiting {
		if err := wakeAt(ctx, &waiting[i], date.Now(ctx), db.Values{}); err != nil {
			return err
		}
	}

	return nil
}

// enrolled are the automations the contact is going through.
func enrolled(contactID uuid.UUID) *db.Query {
	return db.Table("enrollments").WhereEq("enrollments.contact_id", contactID).WhereEq("enrollments.status", models.Enrolled)
}

func left(ctx context.Context, reason string) db.Values {
	return db.Values{
		"status": models.EnrollmentLeft, "reason": reason, "finished_at": date.Now(ctx), "waiting_for": nil, "wake_at": nil,
	}
}

func tracked(ctx context.Context, workspaceID, contactID uuid.UUID, name string, properties map[string]any) error {
	now := date.Now(ctx)
	leaving := db.Table("automation_versions").WhereRaw("flow->>'leave_on' = ?", name)
	_, err := enrolled(contactID).UpdateFrom(ctx, leaving, func(q *db.Query) *db.Query {
		return q.WhereColumn("automation_versions.id", "=", "enrollments.version_id")
	}, left(ctx, name))
	if err != nil {
		return err
	}
	waiting, err := model.Query[models.Enrollment]().WhereEq("contact_id", contactID).WhereEq("status", models.Enrolled).
		WhereEq("waiting_for", name).LockForNoKeyUpdate().Get(ctx)
	if err != nil {
		return err
	}
	for i := range waiting {
		// Clearing what it waits for, while it stays on the step, says that it came.
		if err := wakeAt(ctx, &waiting[i], now, db.Values{"waiting_for": nil}); err != nil {
			return err
		}
	}

	return start(ctx, workspaceID, contactID, properties, func(_ *models.Automation, trigger models.Trigger) bool {
		return trigger.Type == models.OnEvent && trigger.Event == name && matches(trigger.Where, properties)
	})
}

func matches(where map[string]string, properties map[string]any) bool {
	for name, want := range where {
		value := properties[name]
		if number, ok := value.(float64); ok {
			value = strconv.FormatFloat(number, 'f', -1, 64)
		}
		if value == nil || fmt.Sprint(value) != want {
			return false
		}
	}

	return true
}

func start(ctx context.Context, workspaceID, contactID uuid.UUID, properties map[string]any, begins func(*models.Automation, models.Trigger) bool) error {
	active, err := model.Query[models.Automation]().With("version").WhereEq("workspace_id", workspaceID).
		WhereEq("status", models.AutomationActive).OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	for i := range active {
		if active[i].Version == nil || !begins(&active[i], active[i].Version.Flow.V.Trigger) {
			continue
		}
		if _, _, err := Enroll(ctx, &active[i], contactID, properties); err != nil {
			return err
		}
	}

	return nil
}

// Enroll starts the contact on the automation's current version, unless its entry rule says they had their turn.
func Enroll(ctx context.Context, automation *models.Automation, contactID uuid.UUID, properties map[string]any) (enrollment models.Enrollment, started bool, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended(?, 0))", automation.ID.String()+contactID.String()); err != nil {
			return err
		}
		version, err := model.Find[models.AutomationVersion](ctx, *automation.VersionID)
		if err != nil {
			return err
		}
		now := date.Now(ctx)
		last, err := model.Query[models.Enrollment]().WhereEq("automation_id", automation.ID).WhereEq("contact_id", contactID).
			OrderByDesc("started_at").First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil && !mayEnter(version.Flow.V.Entry, &last, now) {
			enrollment = last
			return nil
		}
		at, err := slot(ctx, automation.ID, now)
		if err != nil {
			return err
		}
		if properties == nil {
			properties = map[string]any{}
		}
		enrollment = models.Enrollment{
			WorkspaceID: automation.WorkspaceID, AutomationID: automation.ID, VersionID: version.ID, ContactID: contactID,
			Properties: db.NewJSON(properties), StepID: &version.Flow.V.Steps[0].ID, WakeAt: &at, StartedAt: now,
		}
		if err := model.Create(ctx, &enrollment); err != nil {
			return err
		}
		started = true

		return advanceAt(ctx, enrollment.ID, at)
	})

	return enrollment, started, err
}

// mayEnter says whether somebody who started before may start again. Nobody is in the same automation twice at once.
func mayEnter(entry models.Entry, last *models.Enrollment, now time.Time) bool {
	switch {
	case last.Status == models.Enrolled:
		return false
	case entry.Rule == models.EnterAgain:
		return true
	case entry.Rule == models.EnterAfterDays:
		return !last.StartedAt.AddDate(0, 0, entry.Days).After(now)
	}

	return false
}

// slot is when the next person may start. A mistaken trigger for a whole customer base then goes slowly enough to stop.
func slot(ctx context.Context, automationID uuid.UUID, now time.Time) (time.Time, error) {
	perMinute, err := models.Policy[int](ctx, models.PolicyAutomationEntries)
	if err != nil {
		return now, err
	}
	rows, err := db.Select[struct{ At time.Time }](ctx, `
		update automations set next_entry_at = greatest(coalesce(next_entry_at, ?), ?) + ? * interval '1 microsecond'
		where id = ? returning next_entry_at as at`, now, now, time.Minute.Microseconds()/int64(max(perMinute, 1)), automationID)
	if err != nil || len(rows) == 0 {
		return now, err
	}
	at := rows[0].At.Add(-time.Minute / time.Duration(max(perMinute, 1)))
	if at.Before(now.Add(5 * time.Second)) {
		return now, nil
	}

	return at, nil
}

// Leave takes somebody out before the end.
func Leave(ctx context.Context, enrollment *models.Enrollment, reason string) error {
	return finish(ctx, enrollment, models.EnrollmentLeft, reason)
}

func finish(ctx context.Context, enrollment *models.Enrollment, status models.EnrollmentStatus, reason string) error {
	return model.Update(ctx, enrollment, db.Values{
		"status": status, "reason": models.OptionalString(reason), "finished_at": date.Now(ctx), "waiting_for": nil, "wake_at": nil,
	})
}

func wakeAt(ctx context.Context, enrollment *models.Enrollment, at time.Time, values db.Values) error {
	values["wake_at"] = at
	if err := model.Update(ctx, enrollment, values); err != nil {
		return err
	}

	return advanceAt(ctx, enrollment.ID, at)
}

func advanceAt(ctx context.Context, enrollmentID uuid.UUID, at time.Time) error {
	_, err := queue.DelayUntil(at).Dispatch(ctx, Advance{EnrollmentID: enrollmentID})

	return err
}

// lostAfter is how late somebody is before the job for them counts as lost.
const lostAfter = 5 * time.Minute

// WakeLost picks up people whose job was lost, or came while their automation was paused.
func WakeLost(ctx context.Context) error { return wake(ctx, nil, date.Now(ctx).Add(-lostAfter)) }

// Resume wakes everybody an automation kept waiting while it was paused.
func Resume(ctx context.Context, automationID uuid.UUID) error {
	return wake(ctx, &automationID, date.Now(ctx))
}

func wake(ctx context.Context, automationID *uuid.UUID, before time.Time) error {
	late := db.Table("enrollments").Join("automations", "automations.id", "=", "enrollments.automation_id").
		Select("enrollments.id").
		WhereEq("enrollments.status", models.Enrolled).WhereEq("automations.status", models.AutomationActive).
		Where("enrollments.wake_at", "<=", before)
	if automationID != nil {
		late = late.WhereEq("automations.id", *automationID)
	}
	ids, err := late.Get[struct{ ID uuid.UUID }](ctx)
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(ids, 500) {
		jobs := make([]any, len(chunk))
		for i, row := range chunk {
			jobs[i] = Advance{EnrollmentID: row.ID}
		}
		if _, err := queue.Bulk(ctx, jobs...); err != nil {
			return err
		}
	}

	return nil
}
