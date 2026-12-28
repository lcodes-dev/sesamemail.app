package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func warmUpEachProvider(ctx context.Context) error {
	err := schema.Create(ctx, "sender_providers", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.Double("rate").Default(1)
		table.Timestamp("rate_changed_at").Nullable()
		table.String("health").Length(32).Default("healthy")
		table.Text("health_reason").Nullable()
		table.Timestamp("health_since").Nullable()
		table.String("stage").Length(32).Nullable()
		table.Integer("stage_cap").Default(0)
		table.Integer("usual_day").Default(0)
		table.Integer("clean_days").Default(0)
		table.Boolean("skips_held").Default(false)
		table.Timestamp("recovery_since").Nullable()
		table.ForeignUUID("recovery_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("identity_id", "provider")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "sender_days", func(table *schema.Blueprint) {
		table.ForeignUUID("identity_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.Date("day")
		table.Integer("sent").Default(0)
		table.Integer("over_cap").Default(0)
		table.Boolean("bad").Default(false)

		table.Primary("identity_id", "provider", "day")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "provider_pauses", func(table *schema.Blueprint) {
		table.ForeignUUID("campaign_id").Constrained().CascadeOnDelete()
		table.String("provider").Length(32)
		table.Text("reason")
		table.Timestamp("paused_at")
		table.Timestamp("resumed_at").Nullable()

		table.Primary("campaign_id", "provider")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "identities", func(table *schema.Blueprint) {
		table.String("pace").Length(32).Nullable()
		table.JSON("custom_pace").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.String("pace").Length(32).Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "email_events", func(table *schema.Blueprint) {
		table.String("refusal").Length(32).Nullable()
		table.Boolean("dedicated").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "connection_regions", func(table *schema.Blueprint) {
		table.String("dedicated_pool").Length(64).Nullable()
		table.Timestamp("dedicated_since").Nullable()
		table.JSON("dedicated_ips").Nullable()
		table.Boolean("every_region").Default(false)
		table.Boolean("checks_addresses").Default(false)
	})
	if err != nil {
		return err
	}

	// What senders sent lately counts, so nobody starts over. The ones already sending campaigns keep growing fast.
	_, err = db.Exec(ctx, `
		insert into sender_days (identity_id, provider, day, sent)
		select coalesce(messages.identity_id, campaigns.identity_id), coalesce(email_events.provider, email_domains.provider, 'other'),
		       (email_events.occurred_at at time zone 'UTC')::date, count(*)
		from email_events
		left join messages on messages.id = email_events.message_id
		left join campaigns on campaigns.id = email_events.campaign_id
		left join email_domains on email_domains.domain = split_part(email_events.recipient, '@', 2)
		where email_events.event_type = 'send' and email_events.occurred_at > now() - interval '31 days'
		  and coalesce(messages.identity_id, campaigns.identity_id) is not null
		group by 1, 2, 3`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update identities set pace = 'aggressive'
		where exists (select 1 from campaigns where campaigns.identity_id = identities.id and campaigns.sent > 0)`)
	if err != nil {
		return err
	}

	if _, err := db.Table("policy_parameters").WhereIn("key", []string{"warmup.first_day", "warmup.daily_growth"}).Delete(ctx); err != nil {
		return err
	}
	pace := func(start int, growth float64, every int) map[string]any {
		return map[string]any{"start": start, "growth": growth, "every": every}
	}
	rows := []db.Values{}
	for _, parameter := range []struct {
		key         string
		value       any
		description string
	}{
		{"warmup.paces", map[string]any{
			"conservative": pace(100, 1.5, 2), "moderate": pace(150, 1.5, 1), "aggressive": pace(1000, 1.5, 1),
		}, "Emails a day to each provider: how many at first, and how they grow every so many days"},
		{"pacing.delay_rate", 0.05, "Share of delayed emails past which Sesame slows down for a provider"},
		{"pacing.pause_min_sent", 500, "Emails a campaign sends a provider before its bounces and complaints there are judged"},
		{"pacing.pause_bounce_rate", 0.02, "Bounce rate at a provider that pauses the campaign there"},
		{"pacing.pause_complaint_rate", 0.001, "Complaint rate at a provider that pauses the campaign there"},
		{"recovery.probe_per_day", 20, "Emails a day to a provider that blocks the sender, to notice when it stops"},
		{"recovery.first_share", 0.1, "Share of a usual day a recovery starts with"},
		{"recovery.min_per_day", 100, "The least a recovery starts with"},
	} {
		rows = append(rows, db.Values{"key": parameter.key, "value": db.NewJSON(parameter.value), "description": parameter.description})
	}

	return db.Table("policy_parameters").Insert(ctx, rows...)
}
