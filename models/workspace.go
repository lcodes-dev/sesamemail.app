package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"uuid"

	"app/markdown"
)

type Workspace struct {
	ID              uuid.UUID     `json:"id"`
	Slug            string        `json:"slug"`
	Name            string        `json:"name"`
	SendingStatus   SendingStatus `json:"sending_status"`
	StatusNote      *string       `json:"status_note"`
	HomeRegion      string        `json:"home_region"`
	TrialEndsAt     *time.Time    `json:"trial_ends_at"`
	TrialRemindedAt *time.Time    `json:"-"`
	// PendingCheckoutID is the Creem checkout the owner last started and hasn't finished or dismissed.
	PendingCheckoutID *string    `json:"-"`
	PendingCheckoutAt *time.Time `json:"-"`
	ConversationCount int32      `json:"-" db:",default"`
	// EmailLayout is what goes around the text of its Markdown emails.
	EmailLayout *db.JSON[markdown.Layout] `json:"-"`
	CreatedAt   time.Time                 `json:"created_at"`
	UpdatedAt   time.Time                 `json:"updated_at"`

	Memberships         []Membership         `json:"memberships,omitzero" model:"has_many"`
	Identities          []Identity           `json:"identities,omitzero" model:"has_many"`
	AwsConnection       *AwsConnection       `json:"aws_connection,omitzero" model:"has_one"`
	BillingSubscription *BillingSubscription `json:"billing_subscription,omitzero" model:"has_one"`
	ConnectionRegions   []ConnectionRegion   `json:"connection_regions,omitzero" model:"has_many,scope=Active"`
	ApiKeys             []ApiKey             `json:"api_keys,omitzero" model:"has_many"`
	SendCredentials     []SendCredential     `json:"send_credentials,omitzero" model:"has_many"`
	Segments            []Segment            `json:"segments,omitzero" model:"has_many"`
	WebhookEndpoints    []WebhookEndpoint    `json:"webhook_endpoints,omitzero" model:"has_many"`
	Messages            []Message            `json:"messages,omitzero" model:"has_many"`
	Suppressions        []Suppression        `json:"suppressions,omitzero" model:"has_many"`
	EmailEvents         []EmailEvent         `json:"email_events,omitzero" model:"has_many"`
	ContactLists        []ContactList        `json:"contact_lists,omitzero" model:"has_many"`
	Contacts            []Contact            `json:"contacts,omitzero" model:"has_many"`
	Templates           []Template           `json:"templates,omitzero" model:"has_many"`
	TemplateAssets      []TemplateAsset      `json:"template_assets,omitzero" model:"has_many"`
	McpCalls            []McpCall            `json:"mcp_calls,omitzero" model:"has_many"`
	Campaigns           []Campaign           `json:"campaigns,omitzero" model:"has_many"`
	Inboxes             []Inbox              `json:"inboxes,omitzero" model:"has_many"`
	Conversations       []Conversation       `json:"conversations,omitzero" model:"has_many"`
	SavedReplies        []SavedReply         `json:"saved_replies,omitzero" model:"has_many"`
	SenderRules         []SenderRule         `json:"sender_rules,omitzero" model:"has_many"`
}

type SendingStatus string

const (
	Active SendingStatus = "active"
	Paused SendingStatus = "paused"
)

// Trial is how long every new workspace may use everything before it needs a plan.
const Trial = 7 * 24 * time.Hour

// Layout is the look of its Markdown emails, plain until someone sets one.
func (w *Workspace) Layout() markdown.Layout {
	if w.EmailLayout == nil {
		return markdown.Layout{Color: markdown.DefaultColor}
	}

	return w.EmailLayout.V
}

func (Workspace) RouteKeyName() string { return "slug" }

// InTrial says whether the workspace is still in its free trial.
func (w *Workspace) InTrial(ctx context.Context) bool {
	return w.TrialEndsAt != nil && date.Now(ctx).Before(*w.TrialEndsAt)
}

// Regions are the regions in use; see AwsConnection.Regions.
func (w *Workspace) Regions() *model.Builder[ConnectionRegion] {
	return model.Query[ConnectionRegion]().WhereEq("workspace_id", w.ID).Scope(ActiveRegions)
}

// WorkspacesOf lists the workspaces the user is an active member of, by name.
func WorkspacesOf(user *User) *model.Builder[Workspace] {
	return model.Query[Workspace]().
		HasWhere("memberships", activeFor(user)).
		OrderBy("name")
}

// Traffic is a workspace with its last 24 hours of sending.
type Traffic struct {
	Slug          string              `json:"slug"`
	Name          string              `json:"name"`
	SendingStatus SendingStatus       `json:"sending_status"`
	StatusNote    *string             `json:"status_note"`
	HomeRegion    string              `json:"home_region"`
	Sent          int64               `json:"sent"`
	Bounced       int64               `json:"bounced"`
	Complained    int64               `json:"complained"`
	BillingStatus *SubscriptionStatus `json:"billing_status"`
	CreatedAt     time.Time           `json:"created_at"`
}

// TrafficOf lists every workspace, busiest first.
func TrafficOf(ctx context.Context) ([]Traffic, error) {
	since := date.Now(ctx).Add(-24 * time.Hour)

	return db.Select[Traffic](ctx, `
		select workspaces.slug, workspaces.name, workspaces.sending_status, workspaces.status_note,
		       workspaces.home_region, workspaces.created_at,
		       (select coalesce(sum(to_count + cc_count + bcc_count), 0)::bigint from messages
		        where workspace_id = workspaces.id and created_at >= ?) as sent,
		       events.bounced, events.complained, billing_subscriptions.status as billing_status
		from workspaces
		left join billing_subscriptions on billing_subscriptions.workspace_id = workspaces.id
		cross join lateral (
		    select count(*) filter (where event_type = ?) as bounced,
		           count(*) filter (where event_type = ?) as complained
		    from email_events where workspace_id = workspaces.id and occurred_at >= ?
		) events
		order by sent desc, workspaces.name`,
		since, BounceEvent, ComplaintEvent, since)
}

func UniqueSlug(ctx context.Context, name string) (string, error) {
	base := slugBase(name)

	for slug := base; ; slug = suffixed(base) {
		taken, err := model.Query[Workspace]().WhereEq("slug", slug).Exists(ctx)
		if err != nil || !taken {
			return slug, err
		}
	}
}

const (
	slugLength   = 40
	suffixLength = 7
)

func slugBase(name string) string {
	base := str.Slug(name)
	if len(base) > slugLength-suffixLength {
		base = base[:slugLength-suffixLength]
	}
	base = strings.TrimRight(base, "-")

	if len(base) < 3 {
		return "workspace"
	}

	return base
}

func suffixed(base string) string {
	return base + "-" + strings.ToLower(str.Random(suffixLength-1))
}

// NewSlug is a slug that's very likely free, for factories.
func NewSlug(name string) string {
	return suffixed(slugBase(name))
}

func ViewWorkspace(workspace *Workspace) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		role, err := RoleOf(ctx, workspace.ID, user.ID)
		if err != nil {
			return err
		}
		if role == "" {
			return auth.DenyAsNotFound()
		}

		return nil
	}
}

// AudienceTabs is how many lists and suppressed addresses Audience's two tabs hold.
type AudienceTabs struct {
	Lists      int `json:"lists"`
	Suppressed int `json:"suppressed"`
}

func (w *Workspace) AudienceTabs(ctx context.Context) (AudienceTabs, error) {
	lists, err := model.Related[ContactList](w, "contact_lists").Count(ctx)
	if err != nil {
		return AudienceTabs{}, err
	}
	suppressed, err := model.Related[Suppression](w, "suppressions").Count(ctx)

	return AudienceTabs{lists, suppressed}, err
}

// PlatformWorkspace is the workspace Sesame runs its own audience and mail from: the oldest one a platform owner belongs
// to. It is nil when no platform owner is in a workspace.
func PlatformWorkspace(ctx context.Context) (*Workspace, error) {
	workspace, err := model.Query[Workspace]().
		WhereRaw(`exists (select 1 from memberships join users on users.id = memberships.user_id
			where memberships.workspace_id = workspaces.id and memberships.status = ? and users.platform_role = ?)`,
			MembershipActive, PlatformOwner).
		OrderBy("created_at").
		OrderBy("id").
		First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &workspace, err
}
