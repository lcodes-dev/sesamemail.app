package identities

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/actions"
	"app/models"
	"app/workflows"
)

// DNSChecks is "Check DNS now" on an identity.
type DNSChecks struct{}

func (DNSChecks) Store(r *web.Request) *web.Response {
	_, identity, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	toast, err := check(r, &identity)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", toast)

	return web.Back()
}

// check wakes the identity's run, or starts over when it failed or its run was lost.
func check(ctx context.Context, identity *models.Identity) (string, error) {
	switch identity.Status {
	case models.IdentityVerified:
		return "Already verified.", nil
	case models.IdentityFailed:
		return "Checking again…", actions.RestartVerification(ctx, identity)
	}

	resumed, err := workflow.Resume(ctx, workflows.CheckNow(identity.ID), struct{}{})
	if err == nil && resumed == workflow.ResumeNotFound {
		err = actions.RestartVerification(ctx, identity)
	}

	return "Checking DNS…", err
}
