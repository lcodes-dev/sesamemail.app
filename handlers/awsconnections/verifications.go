package awsconnections

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Verifications tests a saved AWS connection again.
type Verifications struct{}

func (Verifications) Store(r *web.Request) *web.Response {
	workspace, connection, err := managedFromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	retried, err := actions.RetryAwsConnection(r, &workspace, &connection, models.CurrentUser(r), r.IP())
	if err != nil {
		return web.Fail(err)
	}
	if retried {
		inertia.Flash(r, "toast", "Testing the connection again…")
	}

	return web.RedirectRoute("aws-connections.show", "workspace", &workspace, "aws_connection", &connection)
}
