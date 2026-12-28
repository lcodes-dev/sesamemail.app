package models

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"uuid"
)

// ProviderResult is how a campaign's regular readers at one provider reacted, compared with everybody else's.
type ProviderResult struct {
	CampaignID uuid.UUID `json:"campaign_id"`
	Provider   Provider  `json:"provider"`
	IdentityID uuid.UUID `json:"identity_id"`
	Readers    int       `json:"readers"`
	Opened     int       `json:"opened"`
	Clicked    int       `json:"clicked"`
	// OpenRatio and ClickRatio are the provider's rate over the rate of all the others, so a weak subject line cancels out.
	OpenRatio  *float64       `json:"open_ratio"`
	ClickRatio *float64       `json:"click_ratio"`
	Verdict    ProviderHealth `json:"verdict"`
	CreatedAt  time.Time      `json:"created_at"`
}

// PlacementTest is a campaign's email sent to a mailbox of the team's own, who say where it landed.
type PlacementTest struct {
	ID         uuid.UUID `json:"id"`
	CampaignID uuid.UUID `json:"campaign_id"`
	Email      string    `json:"email"`
	Provider   Provider  `json:"provider"`
	Landed     *Landing  `json:"landed"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Landing string

const (
	LandedInbox      Landing = "inbox"
	LandedPromotions Landing = "promotions"
	LandedSpam       Landing = "spam"
	LandedNowhere    Landing = "missing"
)

// PostmasterConnection is the Google account whose Postmaster Tools data the workspace reads.
type PostmasterConnection struct {
	ID           uuid.UUID               `json:"id"`
	WorkspaceID  uuid.UUID               `json:"workspace_id"`
	ConnectedBy  *uuid.UUID              `json:"-"`
	RefreshToken crypt.Encrypted[string] `json:"-"`
	LastError    *string                 `json:"last_error"`
	PulledAt     *time.Time              `json:"pulled_at"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
}

// PostmasterDomain is what Google says about one of the workspace's domains. Found is false when the connected account
// doesn't have it.
type PostmasterDomain struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Domain      string     `json:"domain"`
	Found       bool       `json:"found"`
	Verdict     *string    `json:"verdict"`
	Reason      *string    `json:"reason"`
	AlertedAt   *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// PostmasterDay is a domain's day at Gmail: the share of mail people marked as spam, and the share Gmail refused.
type PostmasterDay struct {
	Domain    string    `json:"domain"`
	Day       date.Date `json:"day"`
	SpamRate  *float64  `json:"spam_rate"`
	ErrorRate *float64  `json:"error_rate"`
}

// LastMailboxesOf are the addresses the workspace sent placement tests to, offered again for the next one.
func LastMailboxesOf(ctx context.Context, workspaceID uuid.UUID) ([]string, error) {
	return db.Table("placement_tests").Join("campaigns", "campaigns.id", "=", "placement_tests.campaign_id").
		WhereEq("campaigns.workspace_id", workspaceID).Distinct().OrderBy("email").Limit(10).Pluck[string](ctx, "email")
}

// RegionVolume is a region's campaign email since a day.
type RegionVolume struct {
	Sent int64
	// Busy counts the days that had at least the number of emails asked about.
	Busy int64
	// Held counts the providers being won back.
	Held int64
}

func RegionVolumeOf(ctx context.Context, regionID uuid.UUID, since date.Date, busyDay int) (RegionVolume, error) {
	rows, err := db.Select[RegionVolume](ctx, `
		select coalesce(sum(sent), 0)::bigint as sent, count(*) filter (where sent >= ?) as busy,
		       (select count(*) from sender_providers join identities on identities.id = sender_providers.identity_id
		        where identities.connection_region_id = ? and stage is not null) as held
		from (
			select day, sum(sent) as sent from sender_days join identities on identities.id = sender_days.identity_id
			where identities.connection_region_id = ? and day >= ? group by day
		) daily`, busyDay, regionID, regionID, since)
	if err != nil {
		return RegionVolume{}, err
	}

	return rows[0], nil
}

// DedicatedShare is how many of 100 delivered campaign emails left from the region's own IPs.
func DedicatedShare(ctx context.Context, region *ConnectionRegion, since time.Time) (int64, error) {
	rows, err := db.Select[int64](ctx, `
		select coalesce(round(100.0 * count(*) filter (where dedicated) / nullif(count(*), 0)), 0)::bigint from email_events
		where workspace_id = ? and region = ? and event_type = ? and dedicated is not null and occurred_at >= ?`,
		region.WorkspaceID, region.Region, DeliveryEvent, since)
	if err != nil {
		return 0, err
	}

	return rows[0], nil
}
