package iam

import (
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
