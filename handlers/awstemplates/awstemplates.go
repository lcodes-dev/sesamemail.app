// Package awstemplates serves the IAM policy and CloudFormation role customers apply to their AWS account.
package awstemplates

import (
	"io"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/aws/iam"
	"app/services"
)

type TemplateQuery struct {
	ExternalID string `json:"external_id"`
}

func (f *TemplateQuery) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ExternalID, rule.Required, rule.Regex(`\A[A-Za-z0-9_+=,.@:/-]{2,256}\z`)))
}

func IAMPolicy(r *web.Request) *web.Response {
	caller, err := workloadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}

	partition := "aws"
	if caller != "" {
		partition = iam.Partition(caller)
	}

	return download("sesame-policy.json", iam.NewPolicy(partition).JSON())
}

func CloudFormation(r *web.Request) *web.Response {
	query, err := r.Query[TemplateQuery]()
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadRequest, Err: err})
	}

	caller, err := workloadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	if caller == "" {
		return web.Abortf(http.StatusNotFound, "This server has no AWS credentials of its own, so it can't assume a role.")
	}

	principal := iam.PrincipalARN(caller)

	return download(iam.TemplateName(), iam.CloudFormationTemplate(iam.Partition(principal), principal, query.ExternalID, ""))
}

// workloadIdentity is the ARN this server runs as, or "" when it has no AWS credentials of its own.
func workloadIdentity(r *web.Request) (string, error) {
	driver, err := services.From(r).AWS()
	if err != nil {
		return "", err
	}

	caller, err := driver.WorkloadIdentity(r)
	if caller == nil {
		return "", err
	}

	return caller.ARN, err
}

func download(name, content string) *web.Response {
	return web.StreamDownload(name, func(w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	})
}
