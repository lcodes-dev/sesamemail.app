package developers

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/access"
	"app/aws"
	"app/aws/iam"
	"app/models"
	"app/services"
)

type SendCredentials struct{}

type CreateSendCredential struct {
	Name   string `json:"name"`
	Region string `json:"region"`
}

type createdSendCredential struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Region           string  `json:"region"`
	ConfigurationSet *string `json:"configuration_set"`
	FromAddress      string  `json:"from_address"`
	SMTPHost         string  `json:"smtp_host"`
	AccessKeyID      string  `json:"access_key_id"`
	SecretAccessKey  string  `json:"secret_access_key"`
	SMTPPassword     string  `json:"smtp_password"`
}

func (SendCredentials) Store(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	var form CreateSendCredential
	err := r.ValidateInto(&form,
		rule.Field(&form.Name, rule.Required, rule.Max(80)),
		rule.Field(&form.Region, rule.Required, models.ReadyRegion(&workspace)),
	)
	if err != nil {
		return web.Fail(err)
	}

	connection, err := models.ConnectionOf(r, &workspace)
	if err != nil {
		return web.Fail(err)
	}
	if connection == nil || connection.Lacks(iam.SendCredentialsSince) {
		return web.Invalid("name", "Update Sesame's permissions in AWS first.")
	}
	region, err := workspace.Regions().WhereEq("region", form.Region).First(r)
	if err != nil {
		return web.Fail(err)
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}

	credentials, err := driver.CreateSendCredentials(r, connection.Target(form.Region), models.NewSendUserName(workspace.Slug))
	if _, denied := errors.AsType[*aws.AccessDenied](err); denied {
		return web.Invalid("name", "Sesame's AWS role needs updated permissions to create send-only keys. "+awsPermissionsHint(connection))
	}
	if errors.Is(err, aws.ErrSendPolicyMissing) {
		return web.Invalid("name", "Sesame couldn't find the send-only IAM policy in this AWS account. "+awsPermissionsHint(connection))
	}
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	credential := models.SendCredential{
		WorkspaceID:     workspace.ID,
		AwsConnectionID: connection.ID,
		Name:            form.Name,
		Region:          form.Region,
		IAMUserName:     credentials.UserName,
		AccessKeyID:     credentials.AccessKeyID,
		CreatedBy:       &user.ID,
	}
	if err := model.Create(r, &credential); err != nil {
		_ = driver.DeleteSendCredentials(r, connection.Target(form.Region), credentials.UserName)
		return web.Fail(err)
	}
	if err := auditSendCredential(r, user, &credential, "send_credential.created"); err != nil {
		return web.Fail(err)
	}
	from, err := defaultFrom(r, &workspace, form.Region)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "send_credential", createdSendCredential{
		ID:               credential.ID.String(),
		Name:             credential.Name,
		Region:           credential.Region,
		ConfigurationSet: region.ConfigSet,
		FromAddress:      from,
		SMTPHost:         smtpHost(form.Region),
		AccessKeyID:      credentials.AccessKeyID,
		SecretAccessKey:  credentials.SecretAccessKey,
		SMTPPassword:     iam.SMTPPassword(credentials.SecretAccessKey, form.Region),
	})

	return web.RedirectRoute("developers.show", "workspace", &workspace)
}

func (SendCredentials) Destroy(r *web.Request) *web.Response {
	workspace := access.Workspace(r)
	if err := auth.Authorize(r, models.ManageAwsConnection(&workspace)); err != nil {
		return web.Fail(err)
	}
	credential, err := model.Related[models.SendCredential](&workspace, "send_credentials").FromRoute(r, "send_credential")
	if err != nil {
		return web.Fail(err)
	}
	if credential.RevokedAt != nil {
		return web.RedirectRoute("developers.show", "workspace", &workspace)
	}

	connection, err := model.Find[models.AwsConnection](r, credential.AwsConnectionID)
	if err != nil {
		return web.Fail(err)
	}
	driver, err := services.From(r).AWS()
	if err != nil {
		return web.Fail(err)
	}
	err = driver.DeleteSendCredentials(r, aws.Target{Connection: credential.AwsConnectionID, Region: credential.Region}, credential.IAMUserName)
	if _, denied := errors.AsType[*aws.AccessDenied](err); denied {
		return web.Invalid("send_credential", "Sesame's AWS role needs updated permissions to revoke this key. "+awsPermissionsHint(&connection))
	}
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &credential, db.Values{"revoked_at": date.Now(r)}); err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if err := auditSendCredential(r, user, &credential, "send_credential.revoked"); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", credential.Name+" was revoked.")

	return web.RedirectRoute("developers.show", "workspace", &workspace)
}

// defaultFrom picks a verified sending address in the credential's region for direct sending's example configuration.
func defaultFrom(ctx context.Context, workspace *models.Workspace, region string) (string, error) {
	identities, err := model.Related[models.Identity](workspace, "identities").
		WhereEq("receiving", false).WhereEq("status", models.IdentityVerified).
		WhereEq("region", region).OrderBy("name").Get(ctx)
	if err != nil {
		return "", err
	}
	var domain string
	for _, identity := range identities {
		switch identity.Kind {
		case models.EmailIdentity:
			return identity.Name, nil
		case models.DomainIdentity:
			if domain == "" {
				domain = identity.Name
			}
		}
	}
	if domain != "" {
		return "hello@" + domain, nil
	}

	return "", nil
}

func awsPermissionsHint(connection *models.AwsConnection) string {
	if connection.StackID == nil {
		return "Update Sesame's IAM policy and the /sesame-send/ managed policy in AWS, then try again."
	}

	return "Update the CloudFormation stack in AWS, then try again."
}

func auditSendCredential(ctx context.Context, user *models.User, credential *models.SendCredential, action string) error {
	_, err := models.Audit{
		ActorType:   models.ActorUser,
		ActorID:     &user.ID,
		Action:      action,
		WorkspaceID: &credential.WorkspaceID,
		TargetType:  "send_credential",
		TargetID:    credential.ID.String(),
		Summary:     map[string]any{"name": credential.Name, "region": credential.Region},
	}.Record(ctx)

	return err
}
