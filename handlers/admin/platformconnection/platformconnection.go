package platformconnection

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Show says which AWS account serves tenant workspaces, with the operator statement an owner accepts to turn
// that on.
func Show(r *web.Request) *web.Response {
	connections, err := model.Query[models.AwsConnection]().WhereEq("status", models.ConnectionReady).With("workspace").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]map[string]any, len(connections))
	for i, connection := range connections {
		if rows[i], err = row(r, &connection); err != nil {
			return web.Fail(err)
		}
	}
	canOperate, err := auth.Can(r, models.OperatePlatform())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/PlatformConnection", inertia.Props{
		"connections":       rows,
		"statement":         models.OperatorStatement,
		"statement_version": models.OperatorStatementVersion,
		"can_operate":       canOperate,
	})
}

func row(ctx context.Context, connection *models.AwsConnection) (map[string]any, error) {
	regions, err := connection.SortedRegions(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(regions))
	for i, region := range regions {
		names[i] = region.Region
	}
	var workspace *string
	if connection.Workspace != nil {
		workspace = &connection.Workspace.Name
	}
	var accepted map[string]any
	acceptance, err := model.Query[models.OperatorAcceptance]().
		WhereEq("aws_connection_id", connection.ID).
		With("user").
		Latest("accepted_at").
		First(ctx)
	if err == nil {
		accepted = map[string]any{"by": acceptance.User.Name, "at": acceptance.AcceptedAt, "version": acceptance.StatementVersion}
	} else if !db.IsNotFound(err) {
		return nil, err
	}

	return map[string]any{
		"id":             connection.ID,
		"workspace":      workspace,
		"account_id":     connection.AccountID,
		"serves_tenants": connection.ServesTenants,
		"regions":        names,
		"accepted":       accepted,
	}, nil
}
