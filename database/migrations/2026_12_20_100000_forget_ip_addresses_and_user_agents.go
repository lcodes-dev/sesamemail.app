package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func forgetIPAddressesAndUserAgents(ctx context.Context) error {
	err := schema.Alter(ctx, "audit_logs", func(table *schema.Blueprint) {
		table.DropColumn("ip")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "consent_records", func(table *schema.Blueprint) {
		table.DropColumn("ip", "user_agent")
	})
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
		update email_events
		set detail = case when event_type = 'open' then null else detail end,
			payload = payload #- '{open,ipAddress}' #- '{open,userAgent}' #- '{click,ipAddress}' #- '{click,userAgent}'
		where event_type in ('open', 'click')`)

	return err
}
