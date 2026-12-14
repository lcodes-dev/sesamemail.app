package iam

import (
	"slices"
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
	if got := NewPolicy("aws-us-gov").Statement[1].Resource; got != "arn:aws-us-gov:sns:*:*:sesame-*" {
		t.Errorf("resource = %q", got)
	}
}

func TestTheEventQueuePolicyAllowsDeadLetterRedrive(t *testing.T) {
	actions, ok := NewPolicy("aws").Statement[2].Action.([]string)
	if !ok || !slices.Contains(actions, "sqs:StartMessageMoveTask") {
		t.Errorf("queue actions = %v; want sqs:StartMessageMoveTask", actions)
	}
}
