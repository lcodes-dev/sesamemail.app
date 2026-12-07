package identities

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"uuid"

	"app/actions"
	"app/models"
)

// AddSender is a domain, or an address at one: the @ tells them apart.
type AddSender struct {
	workspace *models.Workspace

	Name   string `json:"name" transform:"lowercase"`
	Region string `json:"region"`
}

func (f *AddSender) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(254),
			rule.Message(
				rule.Regex(`(?i)\A(?:[a-z0-9.!#$%&'*+/=?^_`+"`"+`{|}~-]+@)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?\z`),
				"That’s not a domain or an email address.",
			)),
		rule.Field(&f.Region, rule.Required, models.ActiveRegion(f.workspace)),
	)
}

type regionChoice struct {
	Region     string `json:"region"`
	Production bool   `json:"production"`
}

type sentCount struct {
	IdentityID uuid.UUID
	Sent       int64
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identities, err := model.Related[models.Identity](&workspace, "identities").
		WithCount("senders").
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	active, err := model.Related[models.WorkspaceRegion](&workspace, "regions").
		WhereEq("status", models.WorkspaceRegionActive).
		With("connection_region").
		OrderBy("region").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	regions := make([]regionChoice, len(active))
	for i, region := range active {
		regions[i] = regionChoice{region.Region, region.ConnectionRegion.Status == models.RegionProduction}
	}
	sent, err := sentIn30Days(r, workspace.ID)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Index", inertia.Props{
		"identities": identities,
		"sent":       sent,
		"regions":    regions,
		"can_manage": canManage,
	})
}

func Show(r *web.Request) *web.Response {
	workspace, identity, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}

	records, err := model.Related[models.DnsRecord](&identity, "dns_records").OrderBy("purpose").OrderBy("host").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	senders, err := model.Related[models.Sender](&identity, "senders").OrderBy("local_part").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	region, err := model.Find[models.WorkspaceRegion](r, identity.WorkspaceRegionID)
	if err != nil {
		return web.Fail(err)
	}
	campaigns, err := waitingCampaigns(&identity).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := auth.Can(r, models.ManageSending(&workspace))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Show", inertia.Props{
		"identity":          identity,
		"records":           records,
		"senders":           senders,
		"campaigns":         campaigns,
		"configuration_set": region.ConfigSet,
		"can_manage":        canManage,
	})
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}
	form := AddSender{workspace: &workspace}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	name, kind := strings.TrimSuffix(form.Name, "."), models.DomainIdentity
	if strings.Contains(name, "@") {
		kind = models.EmailIdentity
	}
	identity, err := actions.AddIdentity(r, models.CurrentUser(r), &workspace, kind, name, form.Region)
	if err != nil {
		return web.Fail(err)
	}

	return RedirectToShow(&workspace, &identity)
}

func Destroy(r *web.Request) *web.Response {
	workspace, identity, err := Find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageSending(&workspace)); err != nil {
		return web.Fail(err)
	}

	_, err = models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &models.CurrentUser(r).ID,
		Action:      "identity.deleted",
		WorkspaceID: &workspace.ID,
		TargetType:  "identity",
		TargetID:    identity.ID.String(),
		Summary:     map[string]any{"name": identity.Name, "region": identity.Region},
	}.Record(r)
	if err != nil {
		return web.Fail(err)
	}

	campaigns, err := waitingCampaigns(&identity).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range campaigns {
		if _, err := actions.PauseCampaign(r, &campaigns[i], models.CurrentUser(r)); err != nil {
			return web.Fail(err)
		}
	}

	inertia.Flash(r, "toast", identity.Name+" was deleted.")
	if err := model.Delete(r, &identity); err != nil {
		return web.Fail(err)
	}
	if err := actions.DeleteFromSES(r, &identity); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("identities.index", "workspace", workspace.Slug)
}

// Find is the workspace and its identity that the route names: another workspace's identity isn't found.
func Find(r *web.Request) (models.Workspace, models.Identity, error) {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return workspace, models.Identity{}, err
	}
	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")

	return workspace, identity, err
}

func RedirectToShow(workspace *models.Workspace, identity *models.Identity) *web.Response {
	return web.RedirectRoute("identities.show", "workspace", workspace.Slug, "identity", identity.ID)
}

// waitingCampaigns would still send from the identity, so deleting it pauses them.
func waitingCampaigns(identity *models.Identity) *model.Builder[models.Campaign] {
	return model.Query[models.Campaign]().
		WhereEq("identity_id", identity.ID).
		WhereIn("status", []models.CampaignStatus{models.CampaignScheduled, models.CampaignSending}).
		OrderBy("created_at")
}

func sentIn30Days(ctx context.Context, workspaceID uuid.UUID) (map[uuid.UUID]int64, error) {
	counts, err := db.Select[sentCount](ctx, `
		select coalesce(messages.identity_id, campaigns.identity_id) as identity_id, count(*) as sent
		from email_events
		left join messages on messages.id = email_events.message_id
		left join campaigns on campaigns.id = email_events.campaign_id
		where email_events.workspace_id = ? and email_events.event_type = 'send' and email_events.occurred_at > ?
		  and coalesce(messages.identity_id, campaigns.identity_id) is not null
		group by 1`,
		workspaceID, date.Now(ctx).Add(-30*24*time.Hour))
	sent := make(map[uuid.UUID]int64, len(counts))
	for _, count := range counts {
		sent[count.IdentityID] = count.Sent
	}

	return sent, err
}
