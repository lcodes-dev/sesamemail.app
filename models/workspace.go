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
)

type Workspace struct {
	ID            uuid.UUID     `json:"id"`
	Slug          string        `json:"slug"`
	Name          string        `json:"name"`
	Mode          WorkspaceMode `json:"mode"`
	SendingStatus SendingStatus `json:"sending_status"`
	StatusNote    *string       `json:"status_note"`
	HomeRegion    string        `json:"home_region"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`

	Memberships    []Membership      `json:"memberships,omitzero" model:"has_many"`
	Identities     []Identity        `json:"identities,omitzero" model:"has_many"`
	AwsConnections []AwsConnection   `json:"aws_connections,omitzero" model:"has_many"`
	Regions        []WorkspaceRegion `json:"regions,omitzero" model:"has_many"`
	ApiKeys        []ApiKey          `json:"api_keys,omitzero" model:"has_many"`
	Messages       []Message         `json:"messages,omitzero" model:"has_many"`
	Suppressions   []Suppression     `json:"suppressions,omitzero" model:"has_many"`
	EmailEvents    []EmailEvent      `json:"email_events,omitzero" model:"has_many"`
	Webhooks       []Webhook         `json:"webhooks,omitzero" model:"has_many"`
	LimitRequests  []LimitRequest    `json:"limit_requests,omitzero" model:"has_many"`
	ContactLists   []ContactList     `json:"contact_lists,omitzero" model:"has_many"`
	Contacts       []Contact         `json:"contacts,omitzero" model:"has_many"`
	Templates      []Template        `json:"templates,omitzero" model:"has_many"`
	TemplateAssets []TemplateAsset   `json:"template_assets,omitzero" model:"has_many"`
	McpCalls       []McpCall         `json:"mcp_calls,omitzero" model:"has_many"`
	Campaigns      []Campaign        `json:"campaigns,omitzero" model:"has_many"`
}

type WorkspaceMode string

const (
	Byo    WorkspaceMode = "byo"
	Tenant WorkspaceMode = "tenant"
)

type SendingStatus string

const (
	Sandbox   SendingStatus = "sandbox"
	Active    SendingStatus = "active"
	Paused    SendingStatus = "paused"
	Suspended SendingStatus = "suspended"
)

func (Workspace) RouteKeyName() string { return "slug" }

// WorkspacesOf lists the workspaces the user is an active member of, by name.
func WorkspacesOf(user *User) *model.Builder[Workspace] {
	return model.Query[Workspace]().
		WhereHas("memberships", ActiveFor(user)).
		OrderBy("name")
}

// TenantTraffic is a tenant with its home region's quota and its last 24 hours of sending.
type TenantTraffic struct {
	Slug          string                 `json:"slug"`
	Name          string                 `json:"name"`
	SendingStatus SendingStatus          `json:"sending_status"`
	StatusNote    *string                `json:"status_note"`
	HomeRegion    string                 `json:"home_region"`
	RegionStatus  *WorkspaceRegionStatus `json:"region_status"`
	DailyQuota    *int32                 `json:"daily_quota"`
	Sent          int64                  `json:"sent"`
	Bounced       int64                  `json:"bounced"`
	Complained    int64                  `json:"complained"`
	BillingStatus *SubscriptionStatus    `json:"billing_status"`
	CreatedAt     time.Time              `json:"created_at"`
}

// TenantTrafficOf lists every tenant, busiest first.
func TenantTrafficOf(ctx context.Context) ([]TenantTraffic, error) {
	since := date.Now(ctx).Add(-24 * time.Hour)

	return db.Select[TenantTraffic](ctx, `
		select workspaces.slug, workspaces.name, workspaces.sending_status, workspaces.status_note,
		       workspaces.home_region, workspaces.created_at,
		       workspace_regions.status as region_status, workspace_regions.daily_quota,
		       (select coalesce(sum(to_count + cc_count + bcc_count), 0)::bigint from messages
		        where workspace_region_id = workspace_regions.id and created_at >= ?) as sent,
		       events.bounced, events.complained, billing_subscriptions.status as billing_status
		from workspaces
		left join billing_subscriptions on billing_subscriptions.workspace_id = workspaces.id
		left join workspace_regions on workspace_regions.workspace_id = workspaces.id
		    and workspace_regions.region = workspaces.home_region
		cross join lateral (
		    select count(*) filter (where event_type = 'bounce') as bounced,
		           count(*) filter (where event_type = 'complaint') as complained
		    from email_events where workspace_id = workspaces.id and occurred_at >= ?
		) events
		where workspaces.mode = ?
		order by sent desc, workspaces.name`,
		since, since, Tenant)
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
