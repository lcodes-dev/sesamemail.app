package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// segmentContacts records who runs each contact's mailbox and what they did with campaign emails, which segments,
// warm-up and reports read, and stores segments. The columns that replace contacts.last_engaged_at start from what
// it and the kept events say.
func segmentContacts(ctx context.Context) error {
	err := schema.Create(ctx, "email_domains", func(table *schema.Blueprint) {
		table.String("domain").Length(253).Primary()
		table.String("provider").Length(16).Nullable()
		table.Boolean("has_mx").Nullable()
		table.Boolean("disposable").Default(false)
		table.Timestamp("checked_at").Nullable()
		table.Timestamp("created_at")

		table.Index("checked_at")
	})
	if err != nil {
		return err
	}
	for provider, domains := range map[string][]string{
		"google":    {"gmail.com", "googlemail.com"},
		"microsoft": {"msn.com", "passport.com", "hotmail.com", "hotmail.it", "hotmail.fr", "hotmail.de", "hotmail.es", "hotmail.co.uk", "outlook.com", "outlook.it", "outlook.fr", "outlook.de", "outlook.es", "outlook.co.uk", "live.com", "live.it", "live.fr", "live.de", "live.es", "live.co.uk"},
		"yahoo":     {"ymail.com", "rocketmail.com", "aol.com", "aim.com", "yahoo.com", "yahoo.it", "yahoo.fr", "yahoo.de", "yahoo.es", "yahoo.co.uk"},
		"apple":     {"icloud.com", "me.com", "mac.com"},
		"libero":    {"libero.it", "virgilio.it", "iol.it", "inwind.it", "blu.it", "giallo.it"},
		"gmx":       {"gmx.de", "gmx.net", "gmx.at", "gmx.ch", "gmx.com", "web.de", "mail.com"},
		"orange":    {"orange.fr", "wanadoo.fr"},
		"laposte":   {"laposte.net"},
		"t_online":  {"t-online.de", "magenta.de"},
	} {
		for _, domain := range domains {
			_, err := db.Exec(ctx, "insert into email_domains (domain, provider, has_mx, checked_at, created_at) values (?, ?, true, now(), now())", domain, provider)
			if err != nil {
				return err
			}
		}
	}
	err = schema.Create(ctx, "contact_engagement", func(table *schema.Blueprint) {
		table.ForeignUUID("contact_id").Primary().Constrained().CascadeOnDelete()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.Timestamp("last_sent_at").Nullable()
		table.Timestamp("last_open_at").Nullable()
		table.Timestamp("last_click_at").Nullable()
		table.Timestamp("last_reply_at").Nullable()
		table.Timestamp("last_engaged_at").Nullable()
		table.Integer("sends_since_engaged").Default(0)

		table.Index("workspace_id", "last_engaged_at")
	})
	if err != nil {
		return err
	}
	err = schema.Create(ctx, "segments", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("list_id").References("contact_lists").CascadeOnDelete()
		table.String("name")
		table.JSONB("filter")
		table.Integer("cached_count").Nullable()
		table.Timestamp("counted_at").Nullable()
		table.Timestamps()

		table.Index("workspace_id")
		table.Index("list_id")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaigns", func(table *schema.Blueprint) {
		table.ForeignUUID("segment_id").Nullable().Constrained().NullOnDelete()
		table.JSONB("audience_filter").Nullable()
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "campaign_recipients", func(table *schema.Blueprint) {
		table.String("provider").Length(16).Default("other")
		table.String("tier").Length(1).Default("C")
	})
	if err != nil {
		return err
	}
	err = schema.Alter(ctx, "email_events", func(table *schema.Blueprint) {
		table.String("provider").Length(16).Nullable()
		table.Boolean("machine").Default(false)

		table.Index("campaign_recipient_id")
	})
	if err != nil {
		return err
	}

	for _, statement := range []string{
		`alter table contacts add column domain text generated always as (split_part(email, '@', 2)) stored`,
		`create index contacts_workspace_id_domain_index on contacts (workspace_id, domain)`,
		`create index contacts_attributes_index on contacts using gin (attributes)`,
		`create index campaign_recipients_contact_id_index on campaign_recipients (contact_id)`,
		`insert into contact_engagement (contact_id, workspace_id, last_sent_at, last_open_at, last_click_at, last_engaged_at, sends_since_engaged)
		 select contacts.id, contacts.workspace_id, sent.last_at, did.opened_at, did.clicked_at, contacts.last_engaged_at,
		        coalesce(sent.since_engaged, 0)
		 from contacts
		 left join lateral (
			select max(sent_at) as last_at,
			       count(*) filter (where contacts.last_engaged_at is null or sent_at > contacts.last_engaged_at) as since_engaged
			from campaign_recipients where contact_id = contacts.id and status = 'sent'
		 ) sent on true
		 left join lateral (
			select max(occurred_at) filter (where event_type = 'open') as opened_at,
			       max(occurred_at) filter (where event_type = 'click') as clicked_at
			from email_events join campaign_recipients on campaign_recipients.id = email_events.campaign_recipient_id
			where campaign_recipients.contact_id = contacts.id and email_events.event_type in ('open', 'click')
		 ) did on true
		 where sent.last_at is not null or contacts.last_engaged_at is not null`,
		`alter table contacts drop column last_engaged_at`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	return nil
}
