package models

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"
)

// AutomationSummary is an automation as the list of them shows it.
type AutomationSummary struct {
	ID       uuid.UUID        `json:"id"`
	Name     string           `json:"name"`
	Status   AutomationStatus `json:"status"`
	Problem  *string          `json:"problem"`
	Trigger  db.JSON[Trigger] `json:"trigger"`
	List     *string          `json:"list"`
	Running  int64            `json:"running"`
	Finished int64            `json:"finished"`
	Sent     int64            `json:"sent"`
}

func AutomationsOf(ctx context.Context, workspaceID uuid.UUID) ([]AutomationSummary, error) {
	return db.Select[AutomationSummary](ctx, `
		select automations.id, automations.name, automations.status, automations.problem, automations.draft->'trigger' as trigger,
		       contact_lists.name as list,
		       (select count(*) from enrollments where automation_id = automations.id and status = ?) as running,
		       (select count(*) from enrollments where automation_id = automations.id and status <> ?) as finished,
		       (select count(*) from enrollment_steps where automation_id = automations.id and outcome = ?) as sent
		from automations left join contact_lists on contact_lists.id = automations.list_id
		where automations.workspace_id = ?
		order by automations.name`, Enrolled, Enrolled, StepSent, workspaceID)
}

// WelcomeOf is the automation that greets people who join the list, or nil.
func WelcomeOf(ctx context.Context, listID uuid.UUID) (*Automation, error) {
	automation, err := model.Query[Automation]().WhereEq("list_id", listID).WhereRaw("draft->'trigger'->>'type' = ?", OnJoined).
		OrderByRaw("status = 'active' desc, created_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &automation, err
}

// Started is since when an automation is on, and how many people it took in.
type Started struct {
	On     *time.Time `json:"on"`
	People int64      `json:"people"`
}

func StartedOf(ctx context.Context, automationID uuid.UUID) (Started, error) {
	rows, err := db.Select[Started](ctx, `
		select (select min(created_at) from automation_versions where automation_id = ?) as "on",
		       (select count(*) from enrollments where automation_id = ?) as people`, automationID, automationID)
	if err != nil || len(rows) == 0 {
		return Started{}, err
	}

	return rows[0], nil
}

// StepCount is what happened at one step of an automation, over all its versions.
type StepCount struct {
	StepID  string `json:"step_id"`
	Waiting int64  `json:"waiting"`
	Sent    int64  `json:"sent"`
	NotSent int64  `json:"not_sent"`
	Yes     int64  `json:"yes"`
	No      int64  `json:"no"`
	Done    int64  `json:"done"`
	Opened  int64  `json:"opened"`
	Clicked int64  `json:"clicked"`
}

func StepCountsOf(ctx context.Context, automationID uuid.UUID) ([]StepCount, error) {
	return db.Select[StepCount](ctx, `
		select step_id, sum(waiting)::bigint as waiting, sum(sent)::bigint as sent, sum(not_sent)::bigint as not_sent, sum(yes)::bigint as yes,
		       sum(no)::bigint as no, sum(done)::bigint as done, sum(opened)::bigint as opened, sum(clicked)::bigint as clicked
		from (
			select step_id, 0 as waiting, count(*) filter (where outcome = 'sent') as sent, count(*) filter (where outcome = 'not_sent') as not_sent,
			       count(*) filter (where outcome = 'yes') as yes, count(*) filter (where outcome = 'no') as no,
			       count(*) filter (where outcome in ('done', 'waited')) as done,
			       count(*) filter (where exists (select 1 from email_events where email_events.message_id = enrollment_steps.message_id
			           and event_type in ('open', 'click') and not machine)) as opened,
			       count(*) filter (where exists (select 1 from email_events where email_events.message_id = enrollment_steps.message_id
			           and event_type = 'click' and not machine)) as clicked
			from enrollment_steps where automation_id = ? group by step_id
			union all
			select step_id, count(*), 0, 0, 0, 0, 0, 0, 0 from enrollments
			where automation_id = ? and status = 'running' and step_id is not null group by step_id
		) counts group by step_id`, automationID, automationID)
}

// TimelineEntry is one thing that happened with a contact.
type TimelineEntry struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	// Title and Detail are the names of what it's about, such as a campaign and its list.
	Title  *string    `json:"title"`
	Detail *string    `json:"detail"`
	LinkID *uuid.UUID `json:"link_id"`
}

const timelinePage = 50

// TimelineOf is what happened with a contact before a moment, newest first: their emails, what the customer's product
// reported, the lists they joined and left, their conversations and their automations.
func TimelineOf(ctx context.Context, contact *Contact, before time.Time) ([]TimelineEntry, error) {
	return db.Select[TimelineEntry](ctx, `
		select * from (
			(select email_events.occurred_at as at, 'email.' || event_type as kind,
			        coalesce(campaigns.name, automations.name, messages.recipients_preview) as title,
			        email_events.detail, coalesce(campaigns.id, automations.id) as link_id
			 from email_events left join campaigns on campaigns.id = email_events.campaign_id
			 left join messages on messages.id = email_events.message_id
			 left join enrollment_steps on enrollment_steps.message_id = messages.id
			 left join automations on automations.id = enrollment_steps.automation_id
			 where email_events.workspace_id = ? and email_events.recipient = ? and email_events.occurred_at < ?
			   and event_type in ('send', 'open', 'click', 'bounce', 'complaint') and not email_events.machine
			 order by email_events.occurred_at desc limit ?)
			union all
			(select occurred_at, 'event', name, nullif(properties::text, '{}'), null from contact_events
			 where contact_id = ? and occurred_at < ? order by occurred_at desc limit ?)
			union all
			(select consent_records.created_at, case when kind = 'unsubscribed' then 'left' else 'joined' end, contact_lists.name, kind, contact_lists.id
			 from consent_records left join contact_lists on contact_lists.id = consent_records.list_id
			 where contact_id = ? and consent_records.created_at < ? order by consent_records.created_at desc limit ?)
			union all
			(select created_at, 'conversation', subject, null, id from conversations
			 where workspace_id = ? and contact_id = ? and created_at < ? order by created_at desc limit ?)
			union all
			(select started_at, 'automation', automations.name, enrollments.status, automations.id
			 from enrollments join automations on automations.id = enrollments.automation_id
			 where contact_id = ? and started_at < ? order by started_at desc limit ?)
		) timeline order by at desc limit ?`,
		contact.WorkspaceID, contact.Email, before, timelinePage,
		contact.ID, before, timelinePage,
		contact.ID, before, timelinePage,
		contact.WorkspaceID, contact.ID, before, timelinePage,
		contact.ID, before, timelinePage, timelinePage)
}
