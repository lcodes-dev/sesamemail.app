package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// protectDeliverability lets a region wait out an SES block, lets a campaign say why it's holding, and adds the
// policies for warm-up, the per-campaign stop and skipping contacts who stopped engaging.
func protectDeliverability(ctx context.Context) error {
	err := schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.Timestamp("blocked_until").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.String("hold_reason").Nullable()
		table.Boolean("skip_unengaged").Default(true)
		table.String("health_stop").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "contacts", func(table *schema.Blueprint) {
		table.Timestamp("last_engaged_at").Nullable()
	})
	if err != nil {
		return err
	}
	// Opens and clicks still within the event retention say who engaged lately.
	_, err = db.Exec(ctx, `
		update contacts set last_engaged_at = engaged.at
		from (select campaign_recipients.contact_id, max(email_events.occurred_at) as at
		      from email_events join campaign_recipients on campaign_recipients.id = email_events.campaign_recipient_id
		      where email_events.event_type in ('open', 'click')
		      group by campaign_recipients.contact_id) engaged
		where contacts.id = engaged.contact_id`)
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "messages", func(table *schema.Blueprint) {
		table.Index("identity_id", "created_at")
	})
	if err != nil {
		return err
	}

	// The old suggestion quarantined at once and sent reports to a mailbox that rarely exists.
	_, err = db.Table("dns_records").WhereEq("purpose", "dmarc").WhereNe("status", "verified").
		Update(ctx, db.Values{"value": "v=DMARC1; p=none"})
	if err != nil {
		return err
	}

	rows := []db.Values{}
	for _, parameter := range []struct {
		key         string
		value       any
		description string
	}{
		{"warmup.enabled", true, "Cap a sending identity's campaign mail per day while it builds a history"},
		{"warmup.first_day", 1000, "Emails a day an identity with no sending history may send"},
		{"warmup.daily_growth", 2.0, "How much an identity's busiest recent day may grow the next day"},
		{"campaign.stop_min_sent", 500, "Campaign emails sent before its bounces and complaints are judged"},
		{"campaign.stop_bounce_rate", 0.05, "Bounce rate that pauses a running campaign"},
		{"campaign.stop_complaint_rate", 0.003, "Complaint rate that pauses a running campaign"},
		{"audience.unengaged_days", 180, "Days without an open or click before a contact counts as unengaged"},
		{"audience.unengaged_min_sends", 5, "Campaign emails a contact must have had before counting as unengaged"},
	} {
		rows = append(rows, db.Values{"key": parameter.key, "value": db.NewJSON(parameter.value), "description": parameter.description})
	}

	return db.Table("policy_parameters").Insert(ctx, rows...)
}
