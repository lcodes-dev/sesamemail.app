// Package enrollments lets the customer's app put people into an automation and take them out.
package enrollments

import (
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/audience"
	"app/automations"
	"app/models"
)

type StartAutomation struct {
	Email      string         `json:"email" transform:"lowercase"`
	Properties map[string]any `json:"properties"`
}

func (f *StartAutomation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(254)))
}

type enrollment struct {
	ID        uuid.UUID               `json:"id"`
	Status    models.EnrollmentStatus `json:"status"`
	StartedAt time.Time               `json:"started_at"`
	// Started is false when the entry rule kept them out: they're in it already, or had their turn.
	Started bool `json:"started"`
}

func Store(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[StartAutomation]()
	if err != nil {
		return web.Fail(err)
	}
	if automation.Status != models.AutomationActive {
		return web.Fail(&actions.SendError{Status: http.StatusConflict, Code: "not_active", Message: "This automation isn't on."})
	}
	contact, _, err := audience.Upsert(r, workspace.ID, audience.NewMember{Email: form.Email})
	if err != nil {
		return web.Fail(err)
	}
	found, started, err := automations.Enroll(r, &automation, contact.ID, form.Properties)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(enrollment{ID: found.ID, Status: found.Status, StartedAt: found.StartedAt, Started: started}).WithStatus(http.StatusAccepted)
}

// Destroy takes somebody out. It succeeds too when they aren't in it.
func Destroy(r *web.Request) *web.Response {
	workspace, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	contact, err := model.Query[models.Contact]().WhereEq("workspace_id", workspace.ID).WhereEq("email", strings.ToLower(r.PathValue("email"))).First(r)
	if db.IsNotFound(err) {
		return web.NoContent()
	} else if err != nil {
		return web.Fail(err)
	}
	running, err := model.Query[models.Enrollment]().WhereEq("automation_id", automation.ID).WhereEq("contact_id", contact.ID).
		WhereEq("status", models.Enrolled).First(r)
	if db.IsNotFound(err) {
		return web.NoContent()
	} else if err != nil {
		return web.Fail(err)
	}
	if err := automations.Leave(r, &running, "taken out by your app"); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

func fromRoute(r *web.Request) (models.Workspace, models.Automation, error) {
	workspace := access.Workspace(r)
	automation, err := model.Query[models.Automation]().WhereEq("workspace_id", workspace.ID).FromRoute(r, "automation")

	return workspace, automation, err
}
