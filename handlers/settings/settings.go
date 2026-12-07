// Package settings shows the AWS connection with its regions and quotas, and the team.
package settings

import (
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"uuid"

	"app/billing"
	"app/handlers/productionaccessrequests"
	"app/models"
	"app/services"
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
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	var connection *models.AwsConnection
	if workspace.Mode == models.Byo {
		if connection, err = models.ConnectionOf(r, &workspace); err != nil {
			return web.Fail(err)
		}
	}
	regions := []models.ConnectionRegion{}
	if connection != nil {
		if regions, err = connection.SortedRegions(r); err != nil {
			return web.Fail(err)
		}
	}
	available := []string{}
	for _, offered := range services.From(r).Sesame.OfferedRegions() {
		if !slices.ContainsFunc(regions, func(region models.ConnectionRegion) bool { return region.Region == offered }) {
			available = append(available, offered)
		}
	}

	memberships, err := model.Related[models.Membership](&workspace, "memberships").With("user").OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	team := make([]member, len(memberships))
	for i, membership := range memberships {
		team[i] = member{membership.ID, membership.User.Name, membership.User.Email, membership.Role, membership.Status, membership.UserID == user.ID}
	}

	canManageAws, err := auth.Can(r, models.ManageAwsConnection(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var draft *productionaccessrequests.Draft
	if canManageAws {
		written, err := productionaccessrequests.DraftFor(r, &workspace)
		if err != nil {
			return web.Fail(err)
		}
		draft = &written
	}
	canManageTeam, err := auth.Can(r, models.ManageTeam(&workspace))
	if err != nil {
		return web.Fail(err)
	}
	var summary *billing.Summary
	if owner, err := auth.Can(r, models.ManageBilling(&workspace)); err != nil {
		return web.Fail(err)
	} else if owner {
		if summary, err = billing.SummaryOf(r, &workspace); err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("settings/Show", inertia.Props{
		"connection":      connection,
		"regions":         regions,
		"available":       available,
		"team":            team,
		"draft":           draft,
		"billing":         summary,
		"can_manage_aws":  canManageAws,
		"can_manage_team": canManageTeam,
	})
}

func Redirect(workspace *models.Workspace) *web.Response {
	return web.RedirectRoute("settings.show", "workspace", workspace.Slug)
}
