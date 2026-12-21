package actions

import (
	"context"
	"fmt"
	"math"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/workflow"
	"uuid"

	"app/aws"
	"app/dns"
	"app/models"
	"app/services"
	"app/website"
	"app/workflows"
)

// ProductionAccessDraft is what Sesame already knows about how the workspace sends, for the questions a production
// access request answers. The answer AWS reads is written from it in the browser, as people adjust it.
type ProductionAccessDraft struct {
	Workspace string       `json:"workspace"`
	MailType  aws.MailType `json:"mail_type"`
	Domain    *string      `json:"domain"`
	// Sends are the kinds of email the workspace sends, from its templates, or typical ones for its mail type.
	Sends     []string `json:"sends"`
	PerDay    int      `json:"per_day"`
	PerSecond int      `json:"per_second"`
	Contacts  int      `json:"contacts"`
	// Contact is where AWS should send its questions: the person asking.
	Contact string `json:"contact"`
	// Granted is a region of the workspace that already has production access, which reviewers like to see.
	Granted *string `json:"granted"`
}

func DraftProductionAccess(ctx context.Context, workspace *models.Workspace) (ProductionAccessDraft, error) {
	draft := ProductionAccessDraft{Workspace: workspace.Name, MailType: aws.Transactional, Contact: models.CurrentUser(ctx).Email}

	domains, err := model.Related[models.Identity](workspace, "identities").
		Scope(models.VerifiedSendingDomains).
		OrderBy("created_at").
		Limit(1).
		Pluck[string](ctx, "name")
	if err != nil {
		return draft, err
	}
	if len(domains) > 0 {
		draft.Domain = &domains[0]
	}

	transactional, err := model.Related[models.Message](workspace, "messages").WhereEq("source", models.FromAPI).Exists(ctx)
	if err != nil {
		return draft, err
	}
	marketing, err := model.Related[models.Campaign](workspace, "campaigns").Exists(ctx)
	if err != nil {
		return draft, err
	}
	switch {
	case transactional && marketing:
		draft.MailType = aws.Both
	case marketing:
		draft.MailType = aws.Marketing
	}

	draft.Sends, err = model.Related[models.Template](workspace, "templates").OrderBy("created_at").Limit(5).Pluck[string](ctx, "name")
	if err != nil {
		return draft, err
	}
	if len(draft.Sends) == 0 {
		draft.Sends = typicalSends[draft.MailType]
	}

	contacts, err := model.Related[models.Contact](workspace, "contacts").Count(ctx)
	if err != nil {
		return draft, err
	}
	since := date.Now(ctx).Add(-30 * 24 * time.Hour)
	sent, err := model.Related[models.Message](workspace, "messages").Where("created_at", ">=", since).Count(ctx)
	if err != nil {
		return draft, err
	}
	draft.Contacts = contacts
	draft.PerDay = expectedPerDay(sent/30, contacts)
	draft.PerSecond = max(1, min(14, int(math.Ceil(float64(draft.PerDay)/400))))

	granted, err := model.Query[models.ConnectionRegion]().Scope(models.ActiveRegions).
		WhereEq("workspace_id", workspace.ID).
		WhereEq("status", models.RegionProduction).
		OrderBy("region").
		Limit(1).
		Pluck[string](ctx, "region")
	if err != nil {
		return draft, err
	}
	if len(granted) > 0 {
		draft.Granted = &granted[0]
	}

	return draft, nil
}

var typicalSends = map[aws.MailType][]string{
	aws.Transactional: {"Receipts", "Password resets", "Account alerts"},
	aws.Marketing:     {"Newsletter", "Product updates"},
	aws.Both:          {"Receipts", "Password resets", "Account alerts", "Newsletter", "Product updates"},
}

// expectedPerDay is a round guess at the first month's daily volume: what the workspace sends now, or its whole
// audience in a day, whichever is more, and never under 100.
func expectedPerDay(daily, contacts int) int {
	n := max(100, daily, contacts)
	magnitude := int(math.Pow(10, math.Floor(math.Log10(float64(n)))))

	return int(math.Ceil(float64(n)/float64(magnitude))) * magnitude
}

// ReadinessCheck is one thing AWS reviewers look at before granting production access.
type ReadinessCheck struct {
	Key         string `json:"key"`
	Ready       bool   `json:"ready"`
	Recommended bool   `json:"recommended"`
	// Detail names what was checked, such as the domain or how many test sends went out.
	Detail string `json:"detail,omitempty"`
	// Record is the DNS name to add a missing DMARC record at.
	Record string `json:"record,omitempty"`
	// Problem says what's wrong with the website.
	Problem website.Problem `json:"problem,omitempty"`
	// IdentityID is the domain whose page fixes a DNS item.
	IdentityID *uuid.UUID `json:"identity_id,omitempty"`
}

// ProductionAccessReadiness checks the region against what AWS reviewers look for. Nothing here stops a request:
// open items are only the usual reasons AWS asks for more detail.
func ProductionAccessReadiness(ctx context.Context, workspace *models.Workspace, region *models.ConnectionRegion) ([]ReadinessCheck, error) {
	identity, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("region", region.Region).
		WhereEq("kind", models.DomainIdentity).
		WhereEq("receiving", false).
		OrderByRaw("status = 'verified' desc, created_at").
		First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return nil, err
	}
	found := err == nil

	domain := ReadinessCheck{Key: "domain"}
	dkim := ReadinessCheck{Key: "dkim"}
	dmarc := ReadinessCheck{Key: "dmarc"}
	mailFrom := ReadinessCheck{Key: "mail_from", Recommended: true}
	site := ReadinessCheck{Key: "website"}
	if found {
		domain.Detail, dmarc.Record = identity.Name, "_dmarc."+dns.OrganizationalDomain(identity.Name)
		domain.Ready = identity.Status == models.IdentityVerified
		dkim.Ready = identity.DkimStatus != nil && *identity.DkimStatus == aws.DkimSuccess
		mailFrom.Ready = identity.MailFromStatus != nil && *identity.MailFromStatus == aws.MailFromSuccess
		for _, check := range []*ReadinessCheck{&domain, &dkim, &dmarc, &mailFrom} {
			check.IdentityID = &identity.ID
		}
		if dmarc.Ready, err = dns.HasDmarc(ctx, services.From(ctx).DNS, identity.Name); err != nil {
			dmarc.Ready = false
		}
		site.Detail = identity.Name
		page, err := services.From(ctx).Websites.Fetch(ctx, "https://"+identity.Name)
		site.Problem = website.Check(page, err, identity.Name)
		site.Ready = site.Problem == ""
	} else {
		site.Problem = website.Unreachable
	}

	sent, bounced, err := sandboxSends(ctx, region)
	if err != nil {
		return nil, err
	}
	tests := ReadinessCheck{Key: "test_sends", Recommended: true, Ready: sent >= 3 && bounced == 0}
	tests.Detail = fmt.Sprintf("%d sent, no bounces", sent)
	if bounced > 0 {
		tests.Detail = fmt.Sprintf("%d sent, %d bounced or complained", sent, bounced)
	}

	return []ReadinessCheck{
		domain,
		dkim,
		dmarc,
		mailFrom,
		site,
		{Key: "events", Ready: region.LastEventAt != nil},
		{Key: "suppression", Ready: true},
		tests,
	}, nil
}

func sandboxSends(ctx context.Context, region *models.ConnectionRegion) (sent, bounced int, err error) {
	messages := func() *model.Builder[models.Message] {
		return model.Query[models.Message]().WhereEq("connection_region_id", region.ID).WhereNotNull("ses_message_id")
	}
	if sent, err = messages().Count(ctx); err != nil {
		return 0, 0, err
	}
	bounced, err = messages().WhereIn("last_event", []string{string(models.BounceEvent), string(models.ComplaintEvent)}).Count(ctx)

	return sent, bounced, err
}

// RequestProductionAccess asks AWS to take the region out of the sandbox, puts the region in review and records who
// asked, all or nothing.
func RequestProductionAccess(ctx context.Context, workspace *models.Workspace, connection *models.AwsConnection, region *models.ConnectionRegion, request aws.ProductionAccessRequest) error {
	run := workflows.RequestProductionAccess{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
		Request:            &request,
	}
	var contact *string
	if len(request.Contacts) > 0 {
		contact = &request.Contacts[0]
	}
	requester := models.CurrentUser(ctx).ID

	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, region, db.Values{
			"status":           models.RegionReview,
			"pa_mail_type":     request.MailType,
			"pa_website_url":   request.WebsiteURL,
			"pa_use_case":      request.UseCase,
			"pa_review_status": aws.ReviewPending,
			"pa_case_id":       nil,
			"pa_requested_at":  date.Now(ctx),
			"pa_requested_by":  requester,
			"pa_contact":       contact,
			"pa_reminded_at":   nil,
		})
		if err != nil {
			return err
		}
		_, err = models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &requester,
			Action:      "production_access.requested",
			WorkspaceID: &workspace.ID,
			TargetType:  "connection_region",
			TargetID:    region.ID.String(),
			Summary:     map[string]any{"region": region.Region, "mail_type": request.MailType},
		}.Record(ctx)
		if err != nil {
			return err
		}
		_, err = workflow.StartOnce(ctx, run.Key(), run)

		return err
	})
}
