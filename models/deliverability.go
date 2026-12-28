package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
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
