package ingest

import (
	"context"
	"log/slog"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"uuid"

	"app/mailbox"
	"app/models"
	"app/services"
)

// RestoreBlocked gives back the contacts suppressed because a provider blocked the sender's IP or refused its mail as
// spam: SES reports those as permanent bounces too, but the addresses work. It also covers what older versions did.
func RestoreBlocked(ctx context.Context) error {
	refused, err := db.Select[struct {
		ID           uuid.UUID
		WorkspaceID  uuid.UUID
		Email        string
		Region       string
		Detail       string
		ConnectionID uuid.UUID
	}](ctx, `
		select suppressions.id, suppressions.workspace_id, suppressions.email, email_events.region, email_events.detail,
		       connection_regions.aws_connection_id as connection_id
		from suppressions
		join email_events on email_events.id = suppressions.email_event_id
		join connection_regions on connection_regions.workspace_id = suppressions.workspace_id and connection_regions.region = email_events.region
			and connection_regions.archived_at is null
		where suppressions.reason = 'bounce' and email_events.event_type = 'bounce'
		  and email_events.detail ~* 'S31[45]0|block ?list|black ?list|blocked|5\.7\.|spam|TSS'`)
	if err != nil {
		return err
	}
	driver, err := services.From(ctx).AWS()
	if err != nil || len(refused) == 0 {
		return err
	}
	for _, one := range refused {
		if mailbox.RefusalIn(one.Detail) == "" {
			continue
		}
		connection, err := model.Find[models.AwsConnection](ctx, one.ConnectionID)
		if err != nil {
			return err
		}
		if err := driver.Unsuppress(ctx, connection.Target(one.Region), one.Email); err != nil {
			slog.WarnContext(ctx, "couldn't lift an SES suppression", "workspace", one.WorkspaceID, "error", err)
			continue
		}
		err = db.Transaction(ctx, func(ctx context.Context) error {
			if _, err := model.Query[models.Suppression]().WhereEq("id", one.ID).Delete(ctx); err != nil {
				return err
			}
			_, err := model.Query[models.Contact]().
				WhereEq("workspace_id", one.WorkspaceID).
				WhereEq("email", one.Email).
				WhereEq("status", models.ContactBounced).
				Update(ctx, db.Values{"status": models.ContactActive})

			return err
		})
		if err != nil {
			return err
		}
	}

	return nil
}
