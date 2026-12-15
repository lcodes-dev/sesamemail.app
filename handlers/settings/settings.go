// Package settings shows the AWS connection with its regions and quotas, and the team.
package settings

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/access"
	"app/actions"
	"app/billing"
	"app/models"
	"app/onboarding"
)

type member struct {
	ID     uuid.UUID               `json:"id"`
	Name   string                  `json:"name"`
	Email  string                  `json:"email"`
	Role   models.Role             `json:"role"`
	Status models.MembershipStatus `json:"status"`
	You    bool                    `json:"you"`
}

func Show(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	regions := []models.ConnectionRegion{}
	if connection != nil {
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}
	team, err := teamOf(r, &workspace, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	canManageAws, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var draft *actions.ProductionAccessDraft
	if canManageAws {
		written, err := actions.DraftProductionAccess(r, &workspace)
		if err != nil {
			return web.Fail(err)
		}
		draft = &written
	}
	canManageTeam, err := auth.Can(r, models.ManageTeam(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var update *receivingUpdate
	if connection != nil && canManageAws {
		if update, err = receivingUpdateOf(r, &workspace, connection); err != nil {
			return web.Fail(err)
		}
	}
	var summary *billing.Summary
	if owner, err := auth.Can(r, models.ManageBilling(&workspace)); err != nil {
		return web.Fail(err)
	} else if owner {
		if summary, err = billing.SummaryOf(r, &workspace); err != nil {
			return web.Fail(err)
		}
	}

	you := models.CurrentUser(r)

	return inertia.Render("settings/Show", inertia.Props{
		"account":          account{you.Name, you.Email, you.MarketingConsentAt},
		"connection":       connection,
		"regions":          regions,
		"available":        actions.RegionsNotConnected(r, regions),
		"team":             team,
		"draft":            draft,
		"billing":          summary,
		"can_manage_aws":   canManageAws,
		"can_manage_team":  canManageTeam,
		"receiving_update": update,
	})
}

func teamOf(ctx context.Context, workspace *models.Workspace, you *models.User) ([]member, error) {
	memberships, err := model.Related[models.Membership](workspace, "memberships").With("user").OrderBy("created_at").Get(ctx)
	team := make([]member, len(memberships))
	for i, membership := range memberships {
		team[i] = member{membership.ID, membership.User.Name, membership.User.Email, membership.Role, membership.Status, membership.UserID == you.ID}
	}

	return team, err
}

// account is the signed-in user's own details, shown above the workspace's settings.
type account struct {
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	MarketingConsentAt *time.Time `json:"marketing_consent_at"`
}

type receivingUpdate struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
}

// receivingUpdateOf asks for the receiving permissions that roles made from an older template lack, once an inbox
// needs them.
func receivingUpdateOf(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection) (*receivingUpdate, error) {
	url, err := onboarding.UpdatePermissionsURL(ctx, connection)
	if err != nil || url == nil {
		return nil, err
	}
	subDomain, err := model.Related[models.Identity](workspace, "identities").WhereEq("receiving", true).OrderBy("created_at").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &receivingUpdate{URL: *url, Domain: subDomain.Name}, nil
}
