package automations

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/automations"
	"app/models"
)

// Enrollments are the people in an automation.
type Enrollments struct{}

func (Enrollments) Destroy(r *web.Request) *web.Response {
	_, automation, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	enrollment, err := model.Query[models.Enrollment]().WhereEq("automation_id", automation.ID).FromRoute(r, "enrollment")
	if err != nil {
		return web.Fail(err)
	}
	if enrollment.Status == models.Enrolled {
		if err := automations.Leave(r, &enrollment, "taken out by hand"); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "toast", "They get nothing more from it.")

	return web.Back()
}
