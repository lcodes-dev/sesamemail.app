package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"uuid"
)

type Membership struct {
	ID              uuid.UUID        `json:"id"`
	WorkspaceID     uuid.UUID        `json:"workspace_id"`
	UserID          uuid.UUID        `json:"user_id"`
	Role            Role             `json:"role"`
	Status          MembershipStatus `json:"status"`
	InviteTokenHash *string          `json:"-"`
	InvitedBy       *uuid.UUID       `json:"invited_by"`
	InvitedAt       *time.Time       `json:"invited_at"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
	User      *User      `json:"user,omitzero" model:"belongs_to"`
}

type Role string

const (
	Owner           Role = "owner"
	Admin           Role = "admin"
	Developer       Role = "developer"
	CampaignManager Role = "campaign_manager"
)

type MembershipStatus string

const (
	MembershipActive  MembershipStatus = "active"
	MembershipInvited MembershipStatus = "invited"
)

const InvitationLifetime = 7 * 24 * time.Hour

func ActiveFor(user *User) func(*model.Builder[Membership]) *model.Builder[Membership] {
	return func(q *model.Builder[Membership]) *model.Builder[Membership] {
		return q.WhereEq("user_id", user.ID).WhereEq("status", MembershipActive)
	}
}

type memberKey struct{ workspace, user uuid.UUID }

var roleOf = laravel.OnceFor(func(ctx context.Context, key memberKey) (Role, error) {
	roles, err := model.Query[Membership]().
		WhereEq("workspace_id", key.workspace).
		WhereEq("user_id", key.user).
		WhereEq("status", MembershipActive).
		Pluck[Role](ctx, "role")
	if err != nil || len(roles) == 0 {
		return "", err
	}

	return roles[0], nil
})

// RoleOf is the user's role in the workspace, empty when they have none.
func RoleOf(ctx context.Context, workspaceID, userID uuid.UUID) (Role, error) {
	return roleOf(ctx, memberKey{workspaceID, userID})
}

// InvitedByToken finds the pending invitation a token opens, or returns a not-found error once it expired.
func InvitedByToken(ctx context.Context, token string) (Membership, error) {
	return model.Query[Membership]().
		WhereEq("invite_token_hash", HashToken(token)).
		WhereEq("status", MembershipInvited).
		WhereGt("invited_at", date.Now(ctx).Add(-InvitationLifetime)).
		With("workspace", "user").
		First(ctx)
}

func HashBytes(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

func HashToken(token string) string {
	return HashBytes([]byte(token))
}

// ManageSending covers senders and API keys: the day-to-day sending setup.
func ManageSending(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only owners, admins and developers can change the sending setup.", Owner, Admin, Developer)
}

// EditTemplates covers editing and approving templates, and connecting AI apps that edit them. Every member may.
func EditTemplates(workspace *Workspace) auth.Ability[User] {
	return ViewWorkspace(workspace)
}

// ManageMarketing covers campaigns and the audience they go to: lists, contacts, imports and suppressions.
func ManageMarketing(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only owners, admins and campaign managers can change campaigns and the audience.", Owner, Admin, CampaignManager)
}

// ManageTeam covers inviting teammates, changing their roles and removing them.
func ManageTeam(workspace *Workspace) auth.Ability[User] {
	return roleAbility(workspace, "Only owners and admins can manage the team.", Owner, Admin)
}

// roleAbility allows the given roles, denies other members with message, and hides the workspace from everyone else.
func roleAbility(workspace *Workspace, message string, allowed ...Role) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		role, err := RoleOf(ctx, workspace.ID, user.ID)
		if err != nil {
			return err
		}

		switch {
		case role == "":
			return auth.DenyAsNotFound()
		case !slices.Contains(allowed, role):
			return auth.Deny(message)
		}

		return nil
	}
}

// MembersWithRoles are the workspace's active members who hold one of the roles, such as the owners and admins
// who hear when sending stops.
func MembersWithRoles(ctx context.Context, workspace *Workspace, roles ...Role) ([]User, error) {
	return model.Query[User]().
		WhereIn("id", model.Query[Membership]().Select("user_id").
			WhereEq("workspace_id", workspace.ID).
			WhereEq("status", MembershipActive).
			WhereIn("role", roles)).
		Get(ctx)
}
