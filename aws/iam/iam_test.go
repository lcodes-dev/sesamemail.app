package iam

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestAssumedRoleSessionsBecomeTheirRole(t *testing.T) {
	for caller, want := range map[string]string{
		"arn:aws:sts::123456789012:assumed-role/sesame-task/1a2b3c":  "arn:aws:iam::123456789012:role/sesame-task",
		"arn:aws-us-gov:sts::123456789012:assumed-role/sesame/i-abc": "arn:aws-us-gov:iam::123456789012:role/sesame",
		"arn:aws:iam::123456789012:user/ci":                          "arn:aws:iam::123456789012:user/ci",
	} {
		if got := PrincipalARN(caller); got != want {
			t.Errorf("PrincipalARN(%q) = %q, want %q", caller, got, want)
		}
	}
}

func TestThePolicyUsesTheCallersPartition(t *testing.T) {
	if got := NewPolicy("aws-us-gov", false).Statement[1].Resource; got != "arn:aws-us-gov:sns:*:*:sesame-*" {
		t.Errorf("resource = %q", got)
	}
}

func TestThePolicyRequiresNoSQSPermissions(t *testing.T) {
	for _, stmt := range NewPolicy("aws", false).Statement {
		if stmt.Sid == "SesameEventQueue" {
			t.Error("unexpected SesameEventQueue SQS statement in IAM policy")
		}
	}
}

func TestVersionSevenAddsSendCredentialPermissions(t *testing.T) {
	if TemplateVersion != 7 || SendCredentialsSince != 7 {
		t.Fatalf("TemplateVersion = %d, SendCredentialsSince = %d", TemplateVersion, SendCredentialsSince)
	}
	if SendPath != "/sesame-send/" {
		t.Errorf("SendPath = %q", SendPath)
	}

	statements := map[string]Statement{}
	for _, stmt := range NewPolicy("aws", false).Statement {
		statements[stmt.Sid] = stmt
	}

	users, ok := statements["SesameSendUsers"]
	if !ok {
		t.Fatal("missing SesameSendUsers statement")
	}
	if users.Resource != "arn:aws:iam::*:user/sesame-send/*" {
		t.Errorf("SesameSendUsers resource = %v", users.Resource)
	}
	for _, action := range []string{
		"iam:CreateUser", "iam:DeleteUser", "iam:CreateAccessKey", "iam:DeleteAccessKey",
		"iam:ListAccessKeys", "iam:ListAttachedUserPolicies", "iam:DetachUserPolicy",
	} {
		if !containsAction(users.Action, action) {
			t.Errorf("SesameSendUsers missing %s", action)
		}
	}

	attach, ok := statements["SesameAttachSendPolicy"]
	if !ok {
		t.Fatal("missing SesameAttachSendPolicy statement")
	}
	if attach.Resource != "arn:aws:iam::*:user/sesame-send/*" || attach.Action != "iam:AttachUserPolicy" {
		t.Errorf("SesameAttachSendPolicy = %+v", attach)
	}
	condition, ok := attach.Condition["ArnLike"].(map[string]string)
	if !ok || condition["iam:PolicyARN"] != "arn:aws:iam::*:policy/sesame-send/*" {
		t.Errorf("SesameAttachSendPolicy condition = %#v", attach.Condition)
	}

	list, ok := statements["SesameListSendPolicy"]
	if !ok {
		t.Fatal("missing SesameListSendPolicy statement")
	}
	if list.Resource != "*" || list.Action != "iam:ListPolicies" {
		t.Errorf("SesameListSendPolicy = %+v", list)
	}
}

func TestSendCredentialStatementsUseThePartition(t *testing.T) {
	statements := map[string]Statement{}
	for _, stmt := range NewPolicy("aws-us-gov", false).Statement {
		statements[stmt.Sid] = stmt
	}
	if got := statements["SesameSendUsers"].Resource; got != "arn:aws-us-gov:iam::*:user/sesame-send/*" {
		t.Errorf("SesameSendUsers resource = %v", got)
	}
	if got := statements["SesameAttachSendPolicy"].Resource; got != "arn:aws-us-gov:iam::*:user/sesame-send/*" {
		t.Errorf("SesameAttachSendPolicy resource = %v", got)
	}
	condition, _ := statements["SesameAttachSendPolicy"].Condition["ArnLike"].(map[string]string)
	if got := condition["iam:PolicyARN"]; got != "arn:aws-us-gov:iam::*:policy/sesame-send/*" {
		t.Errorf("iam:PolicyARN = %q", got)
	}
}

func TestTheTemplateCreatesTheSendOnlyManagedPolicy(t *testing.T) {
	template := CloudFormationTemplate("aws", "arn:aws:iam::123456789012:role/sesame", "external", "", false)
	for _, want := range []string{
		"SesameSendOnlyPolicy:",
		"Type: AWS::IAM::ManagedPolicy",
		"Path: /sesame-send/",
		"Sid: SesameSendOnly",
		"- ses:SendEmail",
		"- ses:SendRawEmail",
		"- ses:SendBulkEmail",
	} {
		if !strings.Contains(template, want) {
			t.Errorf("template missing %q", want)
		}
	}
	if strings.Contains(template, "ManagedPolicyName:") {
		t.Error("template hardcodes ManagedPolicyName; CloudFormation should generate a unique name")
	}
}

func TestSMTPPasswordDerivesTheOfficialVector(t *testing.T) {
	got := SMTPPassword("wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1")
	if got != "BLBM/9hSUELfq8Gw+rU1YcBjkOxGbhT2XG763xVLGWL9" {
		t.Fatalf("SMTPPassword = %q", got)
	}
	decoded, err := base64.StdEncoding.DecodeString(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded) != 33 || decoded[0] != 0x04 {
		t.Errorf("decoded = %x (len %d)", decoded, len(decoded))
	}
}

func containsAction(actions any, want string) bool {
	switch actions := actions.(type) {
	case string:
		return actions == want
	case []string:
		for _, action := range actions {
			if action == want {
				return true
			}
		}
	}

	return false
}
