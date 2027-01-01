package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/aws/iam"
	"app/models"
	"app/tests"
)

func TestKeysAndDirectSendingShareOnePage(t *testing.T) {
	client := tests.New(t)
	user, workspace, _ := sendingMember(client, models.Member)
	_, _, err := models.IssueApiKey(client.Context(), &workspace, "Production app", []models.Scope{models.ScopeAll}, nil, &user)
	check(err)

	client.ActingAs(&user).Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("keys.0.name", "Production app").
		AssertProp("regions.0.smtp_host", "email-smtp.eu-west-1.amazonaws.com").
		AssertProp("regions.0.configuration_set", "sesame-"+workspace.Slug)
}

func TestTheOldPagesRedirect(t *testing.T) {
	client := tests.New(t)
	user, workspace := tests.Member(client, models.Owner)
	base := "/w/" + workspace.Slug
	as := client.ActingAs(&user)

	as.Get(base + "/api-keys").AssertRedirect(base + "/developers")
	as.Get(base + "/direct-sending").AssertRedirect(base + "/developers")
	as.Get(base + "/regions").AssertRedirect(base + "/settings")
}

func TestOwnersCreateSendOnlyCredentials(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	otherRegion := tests.SendingRegion(client, &workspace, "us-east-1")
	otherIdentity := tests.Identity(client, &otherRegion, models.EmailIdentity, "aaa@other.io")
	check(model.Update(client.Context(), &otherIdentity, db.Values{"status": models.IdentityVerified}))
	identity := tests.Identity(client, &region, models.EmailIdentity, "billing@acme.io")
	check(model.Update(client.Context(), &identity, db.Values{"status": models.IdentityVerified}))
	as := client.ActingAs(&user)
	path := "/w/" + workspace.Slug + "/send-credentials"

	response := as.PostJSON(path, map[string]any{"name": "Billing service", "region": region.Region}).
		AssertRedirect("/w/"+workspace.Slug+"/developers").
		AssertFlash("send_credential.name", "Billing service").
		AssertFlash("send_credential.region", "eu-west-1").
		AssertFlash("send_credential.configuration_set", "sesame-"+workspace.Slug).
		AssertFlash("send_credential.smtp_host", "email-smtp.eu-west-1.amazonaws.com").
		AssertFlash("send_credential.from_address", "billing@acme.io")

	flash := response.Flash[map[string]any]("send_credential")
	accessKeyID, _ := flash["access_key_id"].(string)
	secret, _ := flash["secret_access_key"].(string)
	smtpPassword, _ := flash["smtp_password"].(string)
	if accessKeyID == "" || secret == "" || smtpPassword == "" {
		t.Fatalf("flash = %#v", flash)
	}
	if smtpPassword != iam.SMTPPassword(secret, "eu-west-1") {
		t.Errorf("smtp_password = %q, want %q", smtpPassword, iam.SMTPPassword(secret, "eu-west-1"))
	}

	credential := must(model.Related[models.SendCredential](&workspace, "send_credentials").First(client.Context()))
	if credential.Name != "Billing service" || credential.Region != "eu-west-1" ||
		credential.AccessKeyID != accessKeyID || credential.RevokedAt != nil {
		t.Errorf("credential = %+v", credential)
	}
	if credential.CreatedBy == nil || *credential.CreatedBy != user.ID {
		t.Errorf("created_by = %v", credential.CreatedBy)
	}
	if !strings.HasPrefix(credential.IAMUserName, "sesame-send-") {
		t.Errorf("iam_user_name = %q", credential.IAMUserName)
	}
	stored, ok := tests.FakeAWS(client).SendUser(credential.IAMUserName)
	if !ok || stored.AccessKeyID != accessKeyID || stored.SecretAccessKey != secret {
		t.Errorf("IAM user = %+v (exists %v)", stored, ok)
	}

	as.Get("/w/"+workspace.Slug+"/developers").
		AssertInertia("developers/Show").
		AssertProp("send_credentials.0.name", "Billing service").
		AssertProp("send_credentials.0.access_key_id", accessKeyID).
		AssertProp("send_credentials.0.region", "eu-west-1").
		AssertProp("can_manage_aws", true).
		AssertProp("send_permissions_outdated", false)
}

func TestOwnersRevokeSendOnlyCredentials(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	as := client.ActingAs(&user)

	as.PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertRedirect("/w/" + workspace.Slug + "/developers")
	credential := must(model.Related[models.SendCredential](&workspace, "send_credentials").First(client.Context()))

	as.Delete("/w/"+workspace.Slug+"/send-credentials/"+credential.ID.String()).
		AssertRedirect("/w/"+workspace.Slug+"/developers").
		AssertFlash("toast", "Billing service was revoked.")

	if _, ok := tests.FakeAWS(client).SendUser(credential.IAMUserName); ok {
		t.Error("IAM user still exists after revoke")
	}
	credential = must(model.Find[models.SendCredential](client.Context(), credential.ID))
	if credential.RevokedAt == nil {
		t.Error("revoked_at was not set")
	}
	as.Get("/w/"+workspace.Slug+"/developers").AssertPropCount("send_credentials", 0)
}

func TestMembersCantManageSendOnlyCredentials(t *testing.T) {
	client := tests.New(t)
	owner, workspace, region := sendingMember(client, models.Owner)
	asOwner := client.ActingAs(&owner)
	asOwner.PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertRedirect("/w/" + workspace.Slug + "/developers")
	credential := must(model.Related[models.SendCredential](&workspace, "send_credentials").First(client.Context()))

	member := tests.MemberOf(client, &workspace, models.Member)
	asMember := client.ActingAs(&member)
	asMember.PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Other service", "region": region.Region}).
		AssertForbidden()
	asMember.Delete("/w/" + workspace.Slug + "/send-credentials/" + credential.ID.String()).AssertForbidden()
	asMember.Get("/w/"+workspace.Slug+"/developers").AssertProp("can_manage_aws", false)
}

func TestOlderStacksCantCreateSendCredentials(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	connection := must(models.ConnectionOf(client.Context(), &workspace))
	check(model.Update(client.Context(), connection, db.Values{
		"stack_id":         "arn:aws:cloudformation:eu-west-1:123456789012:stack/Sesame-acme/abc",
		"template_version": 6,
	}))
	as := client.ActingAs(&user)

	as.Get("/w/"+workspace.Slug+"/developers").AssertProp("send_permissions_outdated", true)
	as.PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertUnprocessable().
		AssertInvalid("name")
	client.AssertDatabaseCount("send_credentials", 0)
}

func TestMissingSendPolicyIsAValidationError(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	tests.FakeAWS(client).WithoutSendPolicy()

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertUnprocessable().
		AssertInvalid("name")
	client.AssertDatabaseCount("send_credentials", 0)
}

func TestDeniedSendCredentialsAreValidationErrors(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	tests.FakeAWS(client).Deny("iam:CreateUser")

	client.ActingAs(&user).PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertUnprocessable().
		AssertInvalid("name")
	client.AssertDatabaseCount("send_credentials", 0)
}

func TestDeniedRevokeLeavesSendCredentialActive(t *testing.T) {
	client := tests.New(t)
	user, workspace, region := sendingMember(client, models.Owner)
	as := client.ActingAs(&user)
	as.PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertRedirect("/w/" + workspace.Slug + "/developers")
	credential := must(model.Related[models.SendCredential](&workspace, "send_credentials").First(client.Context()))

	tests.FakeAWS(client).Deny("iam:DeleteUser")
	as.DeleteJSON("/w/"+workspace.Slug+"/send-credentials/"+credential.ID.String(), nil).
		AssertUnprocessable().
		AssertInvalid("send_credential")
	credential = must(model.Find[models.SendCredential](client.Context(), credential.ID))
	if credential.RevokedAt != nil {
		t.Error("revoked_at was set despite denied revoke")
	}
}

func TestSendCredentialsAreScopedToTheirWorkspace(t *testing.T) {
	client := tests.New(t)
	owner, workspace, region := sendingMember(client, models.Owner)
	client.ActingAs(&owner).PostJSON("/w/"+workspace.Slug+"/send-credentials", map[string]any{"name": "Billing service", "region": region.Region}).
		AssertRedirect("/w/" + workspace.Slug + "/developers")
	credential := must(model.Related[models.SendCredential](&workspace, "send_credentials").First(client.Context()))

	otherOwner, otherWorkspace, _ := sendingMember(client, models.Owner)
	client.ActingAs(&otherOwner).Delete("/w/" + otherWorkspace.Slug + "/send-credentials/" + credential.ID.String()).
		AssertNotFound()
}
