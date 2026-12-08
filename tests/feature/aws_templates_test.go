package feature_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"app/tests"
)

func TestTheIAMPolicyListsWhatSesameCalls(t *testing.T) {
	body := tests.New(t).Get("/aws/iam-policy.json").AssertOK().Body

	var policy struct{ Statement []json.RawMessage }
	var first struct{ Action []string }
	check(json.Unmarshal([]byte(body), &policy))
	check(json.Unmarshal(policy.Statement[0], &first))
	actions := first.Action
	if !slices.Contains(actions, "ses:CreateConfigurationSet") || !slices.Contains(actions, "ses:SendBulkEmail") {
		t.Errorf("actions = %v; want ses:CreateConfigurationSet and ses:SendBulkEmail", actions)
	}
	if slices.Contains(actions, "ses:CreateTenant") {
		t.Errorf("actions = %v; want no ses:CreateTenant", actions)
	}
}

func TestTheTemplateTrustsThisServersRoleWithTheExternalID(t *testing.T) {
	template := tests.New(t).Get("/aws/cloudformation.yaml?external_id=sesame-abc123").AssertOK().Body

	for _, want := range []string{
		`Default: "arn:aws:iam::123456789012:role/sesame"`,
		`Default: "sesame-abc123"`,
		"sts:ExternalId: !Ref ExternalId",
		`"ses:GetAccount"`,
		"CallbackTopic:\n    Type: String\n    Default: \"\"",
	} {
		if !strings.Contains(template, want) {
			t.Errorf("template lacks %q", want)
		}
	}
	if strings.Contains(template, "NoEcho") {
		t.Error("the external ID is hidden from the console")
	}
}

func TestTheTemplateNeedsAWellformedExternalID(t *testing.T) {
	client := tests.New(t)

	client.Get("/aws/cloudformation.yaml?external_id=%22%0Aevil").AssertStatus(400)
	client.Get("/aws/cloudformation.yaml").AssertStatus(400)
}

func TestTheTemplateNeedsServerCredentials(t *testing.T) {
	client := tests.New(t)
	tests.FakeAWS(client).WithoutWorkloadCredentials()

	client.Get("/aws/cloudformation.yaml?external_id=sesame-abc123").AssertNotFound()
}
