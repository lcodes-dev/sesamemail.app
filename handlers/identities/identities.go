package identities

import (
	"cmp"
	"context"
	"slices"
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
		rule.Field(&f.Region, rule.Required, models.ReadyRegion(f.workspace)),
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

// address is one address the workspace uses: an address identity, a named sender at a domain, or an inbox.
type address struct {
	Address string `json:"address"`
	// IdentityID is the identity it sends through: itself, or its domain.
	IdentityID uuid.UUID             `json:"identity_id"`
	Kind       models.IdentityKind   `json:"kind"`
	Status     models.IdentityStatus `json:"status"`
	Imported   bool                  `json:"imported"`
	Sent       *int64                `json:"sent"`
	Inbox      *inboxLink            `json:"inbox"`
}

type inboxLink struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	ForwardsTo *string   `json:"forwards_to"`
}

// receiving is a domain's in. sub-domain, and the records that point its mail at SES.
type receiving struct {
	ID      uuid.UUID             `json:"id"`
	Name    string                `json:"name"`
	Status  models.IdentityStatus `json:"status"`
	Records []models.DnsRecord    `json:"records"`
}

func Index(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	props, err := addressesPage(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Index", props)
}

// Show opens a domain or address in a drawer over Addresses.
func Show(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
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
	campaigns, err := waitingCampaigns(&identity).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	props, err := addressesPage(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	props["selected"] = inertia.Props{
		"identity":  identity,
		"records":   records,
		"senders":   senders,
		"campaigns": campaigns,
	}

	return inertia.Render("identities/Index", props)
}

func addressesPage(r *web.Request, workspace *models.Workspace) (inertia.Props, error) {
	identities, err := model.Related[models.Identity](workspace, "identities").
		WithCount("senders").
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return nil, err
	}
	active, err := workspace.Regions().
		WhereEq("wiring_status", models.WiringReady).
		OrderBy("region").
		Get(r)
	if err != nil {
		return nil, err
	}
	regions := make([]regionChoice, len(active))
	for i, region := range active {
		regions[i] = regionChoice{region.Region, region.Status == models.RegionProduction}
	}
	sent, err := sentIn30Days(r, workspace.ID)
	if err != nil {
		return nil, err
	}
	addresses, err := addressesOf(r, workspace, identities, sent)
	if err != nil {
		return nil, err
	}
	receiving, err := receivingOf(r, identities)
	if err != nil {
		return nil, err
	}
	canManage, err := auth.Can(r, models.ManageSending(workspace))
	if err != nil {
		return nil, err
	}

	return inertia.Props{
		"identities": slices.DeleteFunc(identities, func(identity models.Identity) bool { return identity.Receiving }),
		"addresses":  addresses,
		"receiving":  receiving,
		"sent":       sent,
		"regions":    regions,
		"can_manage": canManage,
	}, nil
}

func addressesOf(ctx context.Context, workspace *models.Workspace, identities []models.Identity, sent map[uuid.UUID]int64) ([]address, error) {
	domains := map[uuid.UUID]*models.Identity{}
	addresses := []address{}
	for i, identity := range identities {
		switch {
		case identity.Kind == models.DomainIdentity && !identity.Receiving:
			domains[identity.ID] = &identities[i]
		case identity.Kind == models.EmailIdentity:
			addresses = append(addresses, address{
				Address:    identity.Name,
				IdentityID: identity.ID,
				Kind:       models.EmailIdentity,
				Status:     identity.Status,
				Imported:   identity.Imported,
				Sent:       new(sent[identity.ID]),
			})
		}
	}
	atDomain := func(domain *models.Identity, localPart string) address {
		return address{
			Address:    localPart + "@" + domain.Name,
			IdentityID: domain.ID,
			Kind:       models.DomainIdentity,
			Status:     domain.Status,
			Imported:   domain.Imported,
		}
	}

	senders, err := model.Query[models.Sender]().WhereEq("workspace_id", workspace.ID).Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, sender := range senders {
		if domain, ok := domains[sender.IdentityID]; ok {
			addresses = append(addresses, atDomain(domain, sender.LocalPart))
		}
	}
	inboxes, err := model.Related[models.Inbox](workspace, "inboxes").OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, inbox := range inboxes {
		domain, ok := domains[inbox.IdentityID]
		if !ok {
			continue
		}
		link := &inboxLink{ID: inbox.ID, Name: inbox.Name}
		if inbox.Forwarded {
			link.ForwardsTo = new(inbox.ReceivingAddress(domain.Name))
		}
		at := inbox.Address(domain.Name)
		if i := slices.IndexFunc(addresses, func(row address) bool { return row.Address == at }); i >= 0 {
			addresses[i].Inbox = link
		} else {
			row := atDomain(domain, inbox.LocalPart)
			row.Inbox = link
			addresses = append(addresses, row)
		}
	}
	slices.SortFunc(addresses, func(a, b address) int {
		return cmp.Or(cmp.Compare(boolRank(a.Inbox == nil), boolRank(b.Inbox == nil)), cmp.Compare(a.Address, b.Address))
	})

	return addresses, nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// receivingOf is each domain that receives email, keyed by the domain's id.
func receivingOf(ctx context.Context, identities []models.Identity) (map[uuid.UUID]receiving, error) {
	found := map[uuid.UUID]receiving{}
	for i := range identities {
		subDomain := &identities[i]
		if !subDomain.Receiving {
			continue
		}
		at := slices.IndexFunc(identities, func(domain models.Identity) bool {
			return !domain.Receiving && domain.Region == subDomain.Region && models.ReceivingFor(domain.Name) == subDomain.Name
		})
		if at < 0 {
			continue
		}
		records, err := model.Related[models.DnsRecord](subDomain, "dns_records").OrderByDesc("purpose").OrderBy("host").Get(ctx)
		if err != nil {
			return nil, err
		}
		found[identities[at].ID] = receiving{subDomain.ID, subDomain.Name, subDomain.Status, records}
	}

	return found, nil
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

	return web.RedirectRoute("identities.show", "workspace", &workspace, "identity", &identity)
}

func Destroy(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}

	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")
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
