// Package dnschecks is "Check DNS now" on an identity.
package dnschecks

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/actions"
	"app/handlers/identities"
	"app/models"
	"app/workflows"
)

func Store(r *web.Request) *web.Response {
	workspace, identity, err := identities.Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	toast, err := check(r, &identity)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", toast)

	return identities.RedirectToShow(&workspace, &identity)
}

// check wakes the identity's run, or starts over when it failed or its run was lost.
func check(r *web.Request, identity *models.Identity) (string, error) {
	switch identity.Status {
	case models.IdentityVerified:
		return "Already verified.", nil
	case models.IdentityFailed:
		return "Checking again…", actions.RestartVerification(r, identity)
	}

	resumed, err := workflow.Resume(r, workflows.CheckNow(identity.ID), struct{}{})
	if err == nil && resumed == workflow.ResumeNotFound {
		err = actions.RestartVerification(r, identity)
	}

	return "Checking DNS…", err
}
