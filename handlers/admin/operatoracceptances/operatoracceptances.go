package operatoracceptances

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"uuid"

	"app/actions"
	"app/models"
)

type Acceptance struct {
	AwsConnectionID uuid.UUID `json:"aws_connection_id"`
	Accepted        bool      `json:"accepted"`
}

func (f *Acceptance) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AwsConnectionID, rule.Required),
		rule.Field(&f.Accepted, rule.Message(rule.Accepted, "Accept the operator responsibilities to serve tenants.")),
	)
}

// Store accepts the operator statement, which is what turns an account into the one tenant workspaces send
// through.
func Store(r *web.Request) *web.Response {
	if err := auth.Authorize(r, models.OperatePlatform()); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Acceptance]()
	if err != nil {
		return web.Fail(err)
	}

	connection, err := model.Find[models.AwsConnection](r, form.AwsConnectionID)
	if db.IsNotFound(err) {
		return web.Fail(actions.Invalid("aws_connection_id", "That AWS connection no longer exists."))
	} else if err != nil {
		return web.Fail(err)
	}
	if connection.Status != models.ConnectionReady {
		return web.Fail(actions.Invalid("aws_connection_id", "Finish connecting this AWS account first."))
	}
	serving, err := models.ServingConnection(r)
	if err == nil && serving.ID != connection.ID {
		return web.Fail(actions.Invalid("aws_connection_id", "Another AWS account already serves tenants."))
	} else if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	admin := models.CurrentUser(r)
	err = db.Transaction(r, func(ctx context.Context) error {
		acceptance := models.OperatorAcceptance{
			UserID:           admin.ID,
			AwsConnectionID:  connection.ID,
			StatementVersion: models.OperatorStatementVersion,
			IP:               models.ParseIP(r.IP()),
			AcceptedAt:       date.Now(ctx),
		}
		if err := model.Create(ctx, &acceptance); err != nil {
			return err
		}
		if err := model.Update(ctx, &connection, db.Values{"serves_tenants": true}); err != nil {
			return err
		}
		_, err := models.Audit{
			ActorType:  models.ActorPlatformAdmin,
			ActorID:    &admin.ID,
			Action:     "tenants.serving_enabled",
			TargetType: "aws_connection",
			TargetID:   connection.ID.String(),
			IP:         r.IP(),
			Summary:    map[string]any{"account_id": connection.AccountID, "statement_version": models.OperatorStatementVersion},
		}.Record(ctx)

		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "This AWS account now serves tenant workspaces.")

	return web.RedirectRoute("admin.platform-connection.show")
}
