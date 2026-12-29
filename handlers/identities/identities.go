package identities

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/actions"
	"app/aws/iam"
	"app/models"
	"app/onboarding"
)

// AddSender is a domain, or an address at one: the @ tells them apart.
type AddSender struct {
	Name   string `json:"name" transform:"lowercase"`
	Region string `json:"region"`
}

type regionChoice struct {
	Region     string `json:"region"`
	Production bool   `json:"production"`
}

func Index(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	props, _, err := addressesPage(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("identities/Index", props)
}

// Show opens a domain or address in a drawer over Addresses.
func Show(r *web.Request) *web.Response {
	workspace, identity, err := fromRoute(r)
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
	campaigns, err := models.CampaignsWaitingToSendFrom(identity.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	props, connection, err := addressesPage(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	permissionsOutdated := !identity.Receiving && connection != nil && connection.Lacks(iam.DnsSetupSince)
	var updatePermissionsURL *string
	if permissionsOutdated && props["can_manage_aws"] == true {
		if updatePermissionsURL, err = onboarding.UpdatePermissionsURL(r, connection); err != nil {
			return web.Fail(err)
		}
	}
	props["selected"] = inertia.Props{
		"identity":               identity,
		"records":                records,
		"senders":                senders,
		"campaigns":              campaigns,
		"permissions_outdated":   permissionsOutdated,
		"update_permissions_url": updatePermissionsURL,
	}

	return inertia.Render("identities/Index", props)
}

func Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	var form AddSender
	err := r.ValidateInto(&form,
		rule.Field(&form.Name, rule.Required, rule.Max(254),
			rule.Message(
				rule.Regex(`(?i)\A(?:[a-z0-9.!#$%&'*+/=?^_`+"`"+`{|}~-]+@)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{1,59})\.?\z`),
				"That’s not a domain or an email address.",
			)),
		rule.Field(&form.Region, rule.Required, models.ReadyRegion(&workspace)),
	)
	if err != nil {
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
	workspace, identity, err := fromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	err = actions.DeleteIdentity(r, models.CurrentUser(r), &identity)
	if inUse, ok := errors.AsType[*actions.IdentityInUse](err); ok {
		return web.Invalid("identity", inUse.Error())
	} else if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", identity.Name+" was deleted.")

	return web.RedirectRoute("identities.index", "workspace", &workspace)
}

func fromRoute(r *web.Request) (models.Workspace, models.Identity, error) {
	workspace := access.Workspace(r)
	identity, err := model.Related[models.Identity](&workspace, "identities").FromRoute(r, "identity")

	return workspace, identity, err
}

func addressesPage(ctx context.Context, workspace *models.Workspace) (inertia.Props, *models.AwsConnection, error) {
	identities, err := model.Related[models.Identity](workspace, "identities").
		WithCount("senders").
		OrderByDesc("created_at").
		Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	active, err := workspace.Regions().
		WhereEq("wiring_status", models.WiringReady).
		OrderBy("region").
		Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	regions := make([]regionChoice, len(active))
	for i, region := range active {
		regions[i] = regionChoice{region.Region, region.Status == models.RegionProduction}
	}
	sent, err := models.SentPerIdentityIn30Days(ctx, workspace.ID)
	if err != nil {
		return nil, nil, err
	}
	addresses, err := models.AddressesOf(ctx, workspace, identities, sent)
	if err != nil {
		return nil, nil, err
	}
	receiving, err := models.ReceivingByDomain(ctx, identities)
	if err != nil {
		return nil, nil, err
	}
	for i := range identities {
		if !identities[i].ReceivesDirectly {
			continue
		}
		if receiving[identities[i].ID], err = receivingDirectly(ctx, &identities[i]); err != nil {
			return nil, nil, err
		}
	}
	canManageAws, err := auth.Can(ctx, models.ManageAwsConnection(workspace))
	if err != nil {
		return nil, nil, err
	}
	connection, err := models.ConnectionOf(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	var account *string
	available := []string{}
	if connection != nil {
		connected, err := connection.SortedRegions(ctx)
		if err != nil {
			return nil, nil, err
		}
		account, available = connection.AccountID, actions.RegionsNotConnected(ctx, connected)
	}
	sending := make([]models.Identity, 0, len(identities))
	for _, identity := range identities {
		if !identity.Receiving {
			sending = append(sending, identity)
		}
	}

	return inertia.Props{
		"identities":     sending,
		"addresses":      addresses,
		"receiving":      receiving,
		"sent":           sent,
		"regions":        regions,
		"available":      available,
		"account":        account,
		"can_manage_aws": canManageAws,
	}, connection, nil
}

// receivingDirectly is how a domain whose own MX points at SES receives: ready once that record is in place.
func receivingDirectly(ctx context.Context, domain *models.Identity) (models.Receiving, error) {
	receiving := models.Receiving{ID: domain.ID, Name: domain.Name, Status: models.IdentityVerifying, Records: []models.DnsRecord{}}
	mx, err := actions.CheckInboundMx(ctx, domain)
	if err != nil || mx == nil {
		return receiving, err
	}
	receiving.Records = append(receiving.Records, *mx)
	if mx.Status == models.RecordVerified {
		receiving.Status = models.IdentityVerified
	}

	return receiving, nil
}
