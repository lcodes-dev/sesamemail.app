// Package iam writes the IAM policy and CloudFormation role that give Sesame access to a customer's account.
package iam

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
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
	"ses:ListEmailIdentities",
	"ses:DeleteEmailIdentity",
	"ses:PutEmailIdentityMailFromAttributes",
	"ses:PutEmailIdentityConfigurationSetAttributes",
	"ses:CreateDnsSetupUrl",
	"ses:CreateDedicatedIpPool",
	"ses:DeleteDedicatedIpPool",
	"ses:GetDedicatedIps",
	"ses:PutConfigurationSetDeliveryOptions",
	"ses:PutConfigurationSetSuppressionOptions",
	"ses:PutConfigurationSetTrackingOptions",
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
	Sid       string         `json:"Sid"`
	Effect    string         `json:"Effect"`
	Resource  any            `json:"Resource"`
	Action    any            `json:"Action"`
	Condition map[string]any `json:"Condition,omitempty"`
}

type Policy struct {
	Version   string      `json:"Version"`
	Statement []Statement `json:"Statement"`
}

// NewPolicy is what Sesame may do in the customer's account. trackingDomains adds what links on their own domain take.
func NewPolicy(partition string, trackingDomains bool) Policy {
	policy := Policy{
		Version: "2012-10-17",
		Statement: []Statement{
			{Sid: "SesameSes", Effect: "Allow", Resource: "*", Action: sesActions},
			{
				Sid:      "SesameEventTopic",
				Effect:   "Allow",
				Resource: "arn:" + partition + ":sns:*:*:sesame-*",
				Action:   []string{"sns:CreateTopic", "sns:SetTopicAttributes", "sns:Subscribe", "sns:Unsubscribe"},
			},
			{
				Sid:      "SesameReceiving",
				Effect:   "Allow",
				Resource: "*",
				Action: []string{
					"ses:DescribeActiveReceiptRuleSet",
					"ses:DescribeReceiptRuleSet",
					"ses:CreateReceiptRuleSet",
					"ses:SetActiveReceiptRuleSet",
					"ses:CreateReceiptRule",
					"ses:UpdateReceiptRule",
					"ses:DeleteReceiptRule",
				},
			},
			{
				Sid:      "SesameInboundBucket",
				Effect:   "Allow",
				Resource: []string{"arn:" + partition + ":s3:::sesame-inbound-*", "arn:" + partition + ":s3:::sesame-inbound-*/*"},
				Action: []string{
					"s3:CreateBucket",
					"s3:PutBucketPublicAccessBlock",
					"s3:PutBucketPolicy",
					"s3:PutLifecycleConfiguration",
					"s3:GetObject",
					"s3:ListBucket",
				},
			},
			{Sid: "SesameWhoAmI", Effect: "Allow", Resource: "*", Action: "sts:GetCallerIdentity"},
			{
				Sid:      "SesameSendUsers",
				Effect:   "Allow",
				Resource: "arn:" + partition + ":iam::*:user" + SendPath + "*",
				Action: []string{
					"iam:CreateUser",
					"iam:DeleteUser",
					"iam:CreateAccessKey",
					"iam:DeleteAccessKey",
					"iam:ListAccessKeys",
					"iam:ListAttachedUserPolicies",
					"iam:DetachUserPolicy",
				},
			},
			{
				Sid:      "SesameAttachSendPolicy",
				Effect:   "Allow",
				Resource: "arn:" + partition + ":iam::*:user" + SendPath + "*",
				Action:   "iam:AttachUserPolicy",
				Condition: map[string]any{
					"ArnLike": map[string]string{"iam:PolicyARN": "arn:" + partition + ":iam::*:policy" + SendPath + "*"},
				},
			},
			{Sid: "SesameListSendPolicy", Effect: "Allow", Resource: "*", Action: "iam:ListPolicies"},
		},
	}
	if trackingDomains {
		policy.Statement = append(policy.Statement, Statement{
			Sid: "SesameTrackingDomain", Effect: "Allow", Resource: "*",
			Action: []string{"acm:RequestCertificate", "acm:DescribeCertificate", "cloudfront:CreateDistribution"},
		})
	}

	return policy
}

func (p Policy) JSON() string {
	encoded, _ := json.MarshalIndent(p, "", "  ")

	return string(encoded)
}

// TemplateVersion is bumped when the policy changes; connections made from an older version are offered
// "Update permissions".
const TemplateVersion = 7

// The template versions that brought the permissions a feature can't do without: older roles keep every other feature.
const (
	DnsSetupSince        = 4
	ReceivingSince       = 5
	ListsInboundSince    = 6
	DedicatedIPsSince    = 6
	SendCredentialsSince = 7
)

const SendPath = "/sesame-send/"

func TemplateName() string {
	return fmt.Sprintf("sesame-role-v%d.yaml", TemplateVersion)
}

// CloudFormationTemplate serves every customer: quick-create links fill in the parameters, while a downloaded
// copy carries them as defaults. principal is this server's role, so only Sesame's own credentials (with the
// external ID) can assume the customer's role, never the rest of the server's AWS account. Without a callback
// topic the stack only outputs the role ARN, to paste into Sesame.
func CloudFormationTemplate(partition, principal, externalID, callbackTopic string, trackingDomains bool) string {
	policy := strings.ReplaceAll(NewPolicy(partition, trackingDomains).JSON(), "\n", "\n            ")

	return fmt.Sprintf(`AWSTemplateFormatVersion: "2010-09-09"
Description: Role that lets Sesame manage Amazon SES in this account (template v%[5]d).
Parameters:
  SesamePrincipal:
    Type: String
    Default: "%[1]s"
    Description: The IAM role Sesame runs as.
  ExternalId:
    Type: String
    Default: "%[2]s"
    Description: The external ID Sesame gave this connection.
  CallbackTopic:
    Type: String
    Default: "%[3]s"
    Description: Where the stack tells Sesame the role is ready. Leave empty to paste the role ARN instead.
Conditions:
  HasCallback: !Not [!Equals [!Ref CallbackTopic, ""]]
Resources:
  SesameAccessRole:
    Type: AWS::IAM::Role
    Properties:
      RoleName: !Join ["-", ["SesameAccess", !Select [0, !Split ["-", !Select [2, !Split ["/", !Ref AWS::StackId]]]]]]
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
            %[4]s
  SesameSendOnlyPolicy:
    Type: AWS::IAM::ManagedPolicy
    Properties:
      Path: /sesame-send/
      PolicyDocument:
        Version: "2012-10-17"
        Statement:
          - Sid: SesameSendOnly
            Effect: Allow
            Resource: "*"
            Action:
              - ses:SendEmail
              - ses:SendRawEmail
              - ses:SendBulkEmail
  SesameConnection:
    Type: Custom::SesameConnection
    Condition: HasCallback
    Properties:
      ServiceToken: !Ref CallbackTopic
      RoleArn: !GetAtt SesameAccessRole.Arn
      AccountId: !Ref AWS::AccountId
      ExternalId: !Ref ExternalId
      TemplateVersion: "%[5]d"
Outputs:
  RoleArn:
    Value: !GetAtt SesameAccessRole.Arn
`, principal, externalID, callbackTopic, policy, TemplateVersion)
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

// SMTPPassword derives the SES SMTP password from an IAM secret access key for the region's SES endpoint.
func SMTPPassword(secretAccessKey, region string) string {
	key := []byte("AWS4" + secretAccessKey)
	for _, part := range []string{"11111111", region, "ses", "aws4_request"} {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(part))
		key = mac.Sum(nil)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("SendRawEmail"))
	signature := mac.Sum(nil)

	return base64.StdEncoding.EncodeToString(append([]byte{0x04}, signature...))
}
