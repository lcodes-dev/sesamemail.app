package awsconnections

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/aws/iam"
	"app/services"
)

// Templates serves the IAM policy and CloudFormation role customers apply to their AWS account.
type Templates struct{}

type TemplateQuery struct {
	ExternalID string `json:"external_id"`
}

func (f *TemplateQuery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ExternalID, rule.Required, rule.Regex(`\A[A-Za-z0-9_+=,.@:/-]{2,256}\z`)))
}

func (Templates) IAMPolicy(r *web.Request) *web.Response {
	caller, err := workloadARN(r)
	if err != nil {
		return web.Fail(err)
	}

	partition := "aws"
	if caller != "" {
		partition = iam.Partition(caller)
	}

	return web.Attachment("sesame-policy.json", strings.NewReader(iam.NewPolicy(partition, services.From(r).Sesame.TrackingDomains).JSON()))
}

func (Templates) CloudFormation(r *web.Request) *web.Response {
	query, err := r.Query[TemplateQuery]()
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadRequest, Err: err})
	}

	caller, err := workloadARN(r)
	if err != nil {
		return web.Fail(err)
	}
	if caller == "" {
		return web.Abortf(http.StatusNotFound, "This server has no AWS credentials of its own, so it can't assume a role.")
	}

	principal := iam.PrincipalARN(caller)

	return web.Attachment(iam.TemplateName(), strings.NewReader(iam.CloudFormationTemplate(iam.Partition(principal), principal, query.ExternalID, "", services.From(r).Sesame.TrackingDomains)))
}

// workloadARN is the ARN this server runs as, or "" when it has no AWS credentials of its own.
func workloadARN(ctx context.Context) (string, error) {
	caller, err := workloadIdentity(ctx)
	if caller == nil {
		return "", err
	}

	return caller.ARN, err
}
