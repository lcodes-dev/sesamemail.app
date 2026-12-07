// Package iam writes the IAM policy and CloudFormation role that give Sesame access to a customer's account.
package iam

import (
	"encoding/json"
	"fmt"
	"strings"
)

var sesActions = []string{
	"ses:GetAccount",
	"ses:PutAccountDetails",
	"ses:PutAccountSuppressionAttributes",
	"ses:CreateEmailIdentity",
	"ses:GetEmailIdentity",
	"ses:DeleteEmailIdentity",
	"ses:PutEmailIdentityMailFromAttributes",
	"ses:PutEmailIdentityConfigurationSetAttributes",
	"ses:CreateConfigurationSet",
	"ses:CreateConfigurationSetEventDestination",
	"ses:GetConfigurationSetEventDestinations",
	"ses:UpdateConfigurationSetEventDestination",
	"ses:ListSuppressedDestinations",
	"ses:PutSuppressedDestination",
	"ses:DeleteSuppressedDestination",
	"ses:SendEmail",
	"ses:SendBulkEmail",
	"ses:SendRawEmail",
}

type Statement struct {
	Sid      string `json:"Sid"`
	Effect   string `json:"Effect"`
	Resource string `json:"Resource"`
	Action   any    `json:"Action"`
}

type Policy struct {
	Version   string      `json:"Version"`
	Statement []Statement `json:"Statement"`
}

func NewPolicy(partition string) Policy {
	return Policy{
		Version: "2012-10-17",
		Statement: []Statement{
			{Sid: "SesameSes", Effect: "Allow", Resource: "*", Action: sesActions},
			{
				Sid:      "SesameEventTopic",
				Effect:   "Allow",
				Resource: "arn:" + partition + ":sns:*:*:sesame-*",
				Action:   []string{"sns:CreateTopic", "sns:SetTopicAttributes", "sns:Subscribe", "sns:GetSubscriptionAttributes"},
			},
			{
				Sid:      "SesameEventQueue",
				Effect:   "Allow",
				Resource: "arn:" + partition + ":sqs:*:*:sesame-*",
				Action: []string{
					"sqs:CreateQueue",
					"sqs:GetQueueUrl",
					"sqs:GetQueueAttributes",
					"sqs:SetQueueAttributes",
					"sqs:ReceiveMessage",
					"sqs:DeleteMessage",
				},
			},
			{Sid: "SesameWhoAmI", Effect: "Allow", Resource: "*", Action: "sts:GetCallerIdentity"},
		},
	}
}

func (p Policy) JSON() string {
	encoded, _ := json.MarshalIndent(p, "", "  ")

	return string(encoded)
}

// CloudFormationTemplate trusts principal, this server's role, so only Sesame's own credentials (with the
// external ID) can assume the customer's role, never the rest of the server's AWS account.
func CloudFormationTemplate(principal, externalID string) string {
	policy := strings.ReplaceAll(NewPolicy(Partition(principal)).JSON(), "\n", "\n            ")

	return fmt.Sprintf(`AWSTemplateFormatVersion: "2010-09-09"
Description: Role that lets Sesame manage Amazon SES in this account.
Parameters:
  SesamePrincipal:
    Type: String
    Default: "%s"
    Description: The IAM role Sesame runs as.
  ExternalId:
    Type: String
    Default: "%s"
    NoEcho: true
    Description: The external ID shown in Sesame's onboarding.
Resources:
  SesameAccessRole:
    Type: AWS::IAM::Role
    Properties:
      RoleName: SesameAccess
      AssumeRolePolicyDocument:
        Version: "2012-10-17"
        Statement:
          - Effect: Allow
            Principal:
              AWS: !Ref SesamePrincipal
            Action: sts:AssumeRole
            Condition:
              StringEquals:
                sts:ExternalId: !Ref ExternalId
      Policies:
        - PolicyName: SesameSes
          PolicyDocument:
            %s
Outputs:
  RoleArn:
    Value: !GetAtt SesameAccessRole.Arn
`, principal, externalID, policy)
}

// PrincipalARN turns an assumed-role session (arn:<partition>:sts::<account>:assumed-role/<name>/<session>)
// into its role, since a trust policy must name the role itself.
func PrincipalARN(callerARN string) string {
	parts := strings.SplitN(callerARN, ":", 6)
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != "sts" {
		return callerARN
	}

	role, ok := strings.CutPrefix(parts[5], "assumed-role/")
	if !ok {
		return callerARN
	}
	name, _, _ := strings.Cut(role, "/")

	return fmt.Sprintf("arn:%s:iam::%s:role/%s", parts[1], parts[4], name)
}

func Partition(arn string) string {
	if parts := strings.Split(arn, ":"); len(parts) > 1 && parts[1] != "" {
		return parts[1]
	}

	return "aws"
}
