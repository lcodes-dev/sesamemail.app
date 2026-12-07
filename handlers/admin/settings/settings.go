package settings

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/ingest"
	"app/models"
)

type droppedEvents struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

// Show says which AWS account serves tenant workspaces, and how SES events flow back from every connected region.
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
	regions, err := ingest.Health(r)
	if err != nil {
		return web.Fail(err)
	}
	drops, err := db.Select[droppedEvents](r,
		`select reason, sum(count)::bigint as count from ingest_drops where day >= ? group by reason`,
		date.Of(date.Now(r).Add(-7*24*time.Hour)))
	if err != nil {
		return web.Fail(err)
	}
	canOperate, err := auth.Can(r, models.OperatePlatform())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/Settings", inertia.Props{
		"connections":       rows,
		"regions":           regions,
		"drops":             drops,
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
