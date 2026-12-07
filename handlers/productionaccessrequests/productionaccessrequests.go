package productionaccessrequests

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/workflow"

	"app/actions"
	"app/models"
	"app/services/aws"
	"app/workflows"
)

type NewRequest struct {
	Region           string       `json:"region"`
	MailType         aws.MailType `json:"mail_type"`
	WebsiteURL       string       `json:"website_url"`
	UseCase          string       `json:"use_case"`
	Contacts         []string     `json:"contacts"`
	FollowsAwsPolicy bool         `json:"follows_aws_policy"`
	HandlesBounces   bool         `json:"handles_bounces"`
}

func (f *NewRequest) Rules() validation.Rules {
	const confirm = "AWS asks you to confirm this."

	return validation.For(f,
		rule.Field(&f.Region, rule.Required),
		rule.Field(&f.MailType, rule.Required, rule.In(aws.Transactional, aws.Marketing, aws.Both)),
		rule.Field(&f.WebsiteURL, rule.Required, rule.URL, rule.Max(255)).Label("website URL"),
		rule.Field(&f.UseCase, rule.Required, rule.Min(60), rule.Max(5000)).Label("use case"),
		rule.Field(&f.Contacts, rule.Max(4), rule.Each(rule.Email, rule.Distinct).Label("contact")),
		rule.Field(&f.FollowsAwsPolicy, rule.Message(rule.Accepted, confirm)),
		rule.Field(&f.HandlesBounces, rule.Message(rule.Accepted, confirm)),
	)
}

// Draft is a first version of the request, written from the workspace's verified domain and what it already sends.
type Draft struct {
	MailType aws.MailType `json:"mail_type"`
	Domain   *string      `json:"domain"`
	UseCase  string       `json:"use_case"`
}

func DraftFor(ctx context.Context, workspace *models.Workspace) (Draft, error) {
	domains, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("kind", models.DomainIdentity).
		WhereEq("status", models.IdentityVerified).
		OrderBy("created_at").
		Limit(1).
		Pluck[string](ctx, "name")
	if err != nil {
		return Draft{}, err
	}
	transactional, err := model.Related[models.Message](workspace, "messages").WhereEq("source", models.FromAPI).Exists(ctx)
	if err != nil {
		return Draft{}, err
	}
	marketing, err := model.Related[models.Campaign](workspace, "campaigns").Exists(ctx)
	if err != nil {
		return Draft{}, err
	}

	draft := Draft{MailType: aws.Transactional}
	switch {
	case transactional && marketing:
		draft.MailType = aws.Both
	case marketing:
		draft.MailType = aws.Marketing
	}
	from := ""
	if len(domains) > 0 {
		draft.Domain = &domains[0]
		from = " from " + domains[0]
	}

	useCase := []string{workspace.Name + " sends transactional email" + from + ", such as receipts and password resets, triggered by customers' own actions in our app."}
	if draft.MailType == aws.Marketing {
		useCase[0] = workspace.Name + " sends marketing email" + from + "."
	}
	if draft.MailType != aws.Transactional {
		useCase = append(useCase, "Campaigns go to lists where every contact opted in, with a one-click unsubscribe in each email.")
	}
	useCase = append(useCase, "Bounces and complaints come back through SES notifications, and Sesame stops sending to those addresses automatically.")
	draft.UseCase = strings.Join(useCase, " ")

	return draft, nil
}

func Store(r *web.Request) *web.Response {
	workspace, err := model.FromRoute[models.Workspace](r, "workspace")
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewRequest]()
	if err != nil {
		return web.Fail(err)
	}

	connection, region, err := sandboxRegion(r, &workspace, form.Region)
	if err != nil {
		return web.Fail(err)
	}

	request := workflows.RequestProductionAccess{
		ConnectionRegionID: region.ID,
		CredentialVersion:  connection.CredentialVersion,
		Request: &aws.ProductionAccessRequest{
			MailType:   form.MailType,
			WebsiteURL: form.WebsiteURL,
			UseCase:    form.UseCase,
			Contacts:   form.Contacts,
		},
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		err := model.Update(ctx, &region, db.Values{
			"status":           models.RegionReview,
			"pa_mail_type":     form.MailType,
			"pa_website_url":   form.WebsiteURL,
			"pa_use_case":      form.UseCase,
			"pa_review_status": aws.ReviewPending,
			"pa_case_id":       nil,
			"pa_requested_at":  date.Now(ctx),
		})
		if err != nil {
			return err
		}

		_, err = models.Audit{
			ActorType:   models.ActorUser,
			ActorID:     &models.CurrentUser(ctx).ID,
			Action:      "production_access.requested",
			WorkspaceID: &workspace.ID,
			TargetType:  "connection_region",
			TargetID:    region.ID.String(),
			IP:          r.IP(),
			Summary:     map[string]any{"region": region.Region, "mail_type": form.MailType},
		}.Record(ctx)
		if err != nil {
			return err
		}

		_, err = workflow.StartOnce(ctx, request.Key(), request)

		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Production access requested for "+region.Region+".")

	return web.Back()
}

func sandboxRegion(ctx context.Context, workspace *models.Workspace, name string) (*models.AwsConnection, models.ConnectionRegion, error) {
	connection, err := models.ConnectionOf(ctx, workspace)
	if err != nil {
		return nil, models.ConnectionRegion{}, err
	}
	if connection == nil {
		return nil, models.ConnectionRegion{}, actions.Invalid("region", "Connect your AWS account first.")
	}

	region, err := model.Related[models.ConnectionRegion](connection, "regions").WhereEq("region", name).First(ctx)
	switch {
	case db.IsNotFound(err):
		return nil, region, actions.Invalid("region", name+" isn't enabled for this workspace.")
	case err != nil:
		return nil, region, err
	case region.Status != models.RegionSandbox:
		return nil, region, actions.Invalid("region", region.Region+" isn't in the sandbox.")
	}

	return connection, region, nil
}
