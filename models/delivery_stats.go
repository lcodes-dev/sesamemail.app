package models

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"uuid"
)

// DeliveryStats is what became of a group of emails. Opened and Clicked count the emails people reacted to, and leave
// out what mail apps and scanners do by themselves. Unsubscribed counts who left the list within a week of a campaign.
type DeliveryStats struct {
	// Group is the day, campaign, sender or provider the numbers are for, or empty for all of them.
	Group        string `json:"group"`
	Name         string `json:"name"`
	Sent         int64  `json:"sent"`
	Delivered    int64  `json:"delivered"`
	Delayed      int64  `json:"delayed"`
	HardBounced  int64  `json:"hard_bounced"`
	SoftBounced  int64  `json:"soft_bounced"`
	Complained   int64  `json:"complained"`
	Opened       int64  `json:"opened"`
	Clicked      int64  `json:"clicked"`
	Unsubscribed int64  `json:"unsubscribed"`
}

func (s DeliveryStats) BounceRate() float64    { return rate(s.HardBounced, s.Sent) }
func (s DeliveryStats) ComplaintRate() float64 { return rate(s.Complained, s.Delivered) }

func rate(part, whole int64) float64 {
	if whole == 0 {
		return 0
	}

	return float64(part) / float64(whole)
}

type StatsGroup string

const (
	ByNothing  StatsGroup = ""
	ByDay      StatsGroup = "day"
	ByCampaign StatsGroup = "campaign"
	ByIdentity StatsGroup = "identity"
	ByProvider StatsGroup = "provider"
)

// StatsQuery picks the emails to count, by when their events happened, and how to group them.
type StatsQuery struct {
	WorkspaceID uuid.UUID
	From, To    time.Time
	GroupBy     StatsGroup
	Stream      Stream
	CampaignID  *uuid.UUID
	IdentityID  *uuid.UUID
	Provider    Provider
}

var statsGroups = map[StatsGroup]struct{ value, name string }{
	ByNothing:  {"''", "''"},
	ByDay:      {"to_char(at at time zone 'UTC', 'YYYY-MM-DD')", "''"},
	ByCampaign: {"campaign_id::text", "(select name from campaigns where id::text = grouped.key)"},
	ByIdentity: {"identity_id::text", "(select name from identities where id::text = grouped.key)"},
	ByProvider: {"provider", "''"},
}

// DeliveryStatsOf answers the stats API, the Deliverability page and the detectors, so they always agree.
func DeliveryStatsOf(ctx context.Context, q StatsQuery) ([]DeliveryStats, error) {
	group, ok := statsGroups[q.GroupBy]
	if !ok {
		return nil, fmt.Errorf("can't group stats by %q", q.GroupBy)
	}
	where, args := []string{"true"}, []any{q.WorkspaceID, q.From, q.To, q.WorkspaceID, q.From, q.To}
	only := func(condition string, value any) {
		where, args = append(where, condition), append(args, value)
	}
	if q.Stream != "" {
		only("stream = ?", q.Stream)
	}
	if q.CampaignID != nil {
		only("campaign_id = ?", *q.CampaignID)
	}
	if q.IdentityID != nil {
		only("identity_id = ?", *q.IdentityID)
	}
	if q.Provider != "" {
		only("provider = ?", q.Provider)
	}
	if q.GroupBy == ByCampaign || q.GroupBy == ByIdentity {
		where = append(where, group.value+" is not null")
	}

	return db.Select[DeliveryStats](ctx, `
		with moments as (
			select email_events.occurred_at as at, email_events.event_type as what, case when email_events.refusal is null then email_events.subtype end as subtype, email_events.machine,
			       email_events.stream, email_events.campaign_id, coalesce(email_events.provider, 'other') as provider,
			       coalesce(messages.identity_id, campaigns.identity_id) as identity_id,
			       email_events.ses_message_id || email_events.recipient as email
			from email_events
			left join messages on messages.id = email_events.message_id
			left join campaigns on campaigns.id = email_events.campaign_id
			where email_events.workspace_id = ? and email_events.occurred_at >= ? and email_events.occurred_at < ?
			  and email_events.refusal is distinct from 'validation'
			union all
			select consent_records.created_at, 'unsubscribe', null, false, 'marketing', last.campaign_id,
			       last.provider, last.identity_id, consent_records.id::text
			from consent_records
			join lateral (
				select campaigns.id as campaign_id, campaigns.identity_id, campaign_recipients.provider
				from campaign_recipients join campaigns on campaigns.id = campaign_recipients.campaign_id
				where campaign_recipients.contact_id = consent_records.contact_id and campaigns.list_id = consent_records.list_id
				  and campaign_recipients.sent_at between consent_records.created_at - interval '7 days' and consent_records.created_at
				order by campaign_recipients.sent_at desc limit 1
			) last on true
			where consent_records.workspace_id = ? and consent_records.kind = 'unsubscribed'
			  and consent_records.created_at >= ? and consent_records.created_at < ?
		), grouped as (
			select `+group.value+` as key,
			       count(*) filter (where what = 'send') as sent,
			       count(*) filter (where what = 'delivery') as delivered,
			       count(distinct email) filter (where what = 'delivery_delay') as delayed,
			       count(*) filter (where what = 'bounce' and subtype = 'Permanent') as hard_bounced,
			       count(*) filter (where what = 'bounce' and subtype is distinct from 'Permanent') as soft_bounced,
			       count(*) filter (where what = 'complaint') as complained,
			       count(distinct email) filter (where what = 'open' and not machine) as opened,
			       count(distinct email) filter (where what = 'click' and not machine) as clicked,
			       count(*) filter (where what = 'unsubscribe') as unsubscribed
			from moments
			where `+strings.Join(where, " and ")+`
			group by 1
		)
		select key as "group", coalesce(`+group.name+`, '') as name, sent, delivered, delayed, hard_bounced, soft_bounced,
		       complained, opened, clicked, unsubscribed
		from grouped
		order by case when ? then key end, sent desc, key`, append(args, q.GroupBy == ByDay)...)
}
