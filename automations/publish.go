package automations

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/models"
)

// Publish makes the draft what new people go through, and turns the automation on. The reason says what to fix first.
func Publish(ctx context.Context, workspace *models.Workspace, automation *models.Automation, user *models.User) (reason string, err error) {
	if reason, err := Check(ctx, workspace, automation); err != nil || reason != "" {
		return reason, err
	}

	return "", db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[models.Automation]().WhereEq("id", automation.ID).LockForNoKeyUpdate().First(ctx); err != nil {
			return err
		}
		earlier, err := model.Query[models.AutomationVersion]().WhereEq("automation_id", automation.ID).Count(ctx)
		if err != nil {
			return err
		}
		version := models.AutomationVersion{
			AutomationID: automation.ID, Number: int(earlier) + 1, Flow: automation.Draft, PublishedBy: &user.ID, CreatedAt: date.Now(ctx),
		}
		if err := model.Create(ctx, &version); err != nil {
			return err
		}
		if err := model.Update(ctx, automation, db.Values{"status": models.AutomationActive, "version_id": version.ID, "problem": nil}); err != nil {
			return err
		}

		return Resume(ctx, automation.ID)
	})
}

const liveVersion = `(automations.version_id = automation_versions.id
	or exists (select 1 from enrollments where enrollments.version_id = automation_versions.id and enrollments.status = 'running'))`

// UsingEmail is the name of an automation that sends a version of the template to somebody now or later, or "".
func UsingEmail(ctx context.Context, templateID uuid.UUID) (string, error) {
	return using(ctx, liveVersion+` and exists (select 1 from template_versions where template_versions.template_id = ?
		and jsonb_path_exists(automation_versions.flow, '$.**.template_version_id ? (@ == $id)', jsonb_build_object('id', template_versions.id)))`, templateID)
}

// UsingList is the name of an automation that writes to the list, or puts people on it, or "".
func UsingList(ctx context.Context, listID uuid.UUID) (string, error) {
	return using(ctx, `(automations.list_id = ? or (`+liveVersion+`
		and jsonb_path_exists(automation_versions.flow, '$.**.join_id ? (@ == $id)', jsonb_build_object('id', ?::text))))`, listID, listID)
}

func using(ctx context.Context, condition string, args ...any) (string, error) {
	name, err := db.SelectOne[string](ctx, `
		select automations.name from automations left join automation_versions on automation_versions.automation_id = automations.id
		where `+condition+`
		order by automations.name limit 1`, args...)
	if db.IsNotFound(err) {
		return "", nil
	}

	return name, err
}
