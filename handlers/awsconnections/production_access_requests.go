package awsconnections

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/aws"
	"app/models"
)

type ProductionAccessRequests struct{}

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

func (ProductionAccessRequests) Store(r *web.Request) *web.Response {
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

	err = actions.RequestProductionAccess(r, &workspace, connection, &region, aws.ProductionAccessRequest{
		MailType:   form.MailType,
		WebsiteURL: form.WebsiteURL,
		UseCase:    form.UseCase,
		Contacts:   form.Contacts,
	}, r.IP())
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

	region, err := connection.Regions().WhereEq("region", name).First(ctx)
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
