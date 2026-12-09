use serde_json::{Value, json};

const SES_ACTIONS: [&str; 19] = [
    "ses:GetAccount",
    "ses:PutAccountDetails",
    "ses:PutAccountSuppressionAttributes",
    "ses:CreateEmailIdentity",
    "ses:GetEmailIdentity",
    "ses:ListEmailIdentities",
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
];

pub fn policy(partition: &str) -> Value {
    json!({
        "Version": "2012-10-17",
        "Statement": [
            { "Sid": "SesameSes", "Effect": "Allow", "Resource": "*", "Action": SES_ACTIONS },
            {
                "Sid": "SesameEventTopic",
                "Effect": "Allow",
                "Resource": format!("arn:{partition}:sns:*:*:sesame-*"),
                "Action": ["sns:CreateTopic", "sns:SetTopicAttributes", "sns:Subscribe", "sns:GetSubscriptionAttributes"],
            },
            {
                "Sid": "SesameEventQueue",
                "Effect": "Allow",
                "Resource": format!("arn:{partition}:sqs:*:*:sesame-*"),
                "Action": [
                    "sqs:CreateQueue",
                    "sqs:GetQueueUrl",
                    "sqs:GetQueueAttributes",
                    "sqs:SetQueueAttributes",
                    "sqs:ReceiveMessage",
                    "sqs:DeleteMessage",
                ],
            },
            {
                "Sid": "SesameReceiving",
                "Effect": "Allow",
                "Resource": "*",
                "Action": [
                    "ses:DescribeActiveReceiptRuleSet",
                    "ses:CreateReceiptRuleSet",
                    "ses:SetActiveReceiptRuleSet",
                    "ses:CreateReceiptRule",
                    "ses:UpdateReceiptRule",
                    "ses:DeleteReceiptRule",
                ],
            },
            {
                "Sid": "SesameInboundBucket",
                "Effect": "Allow",
                "Resource": [format!("arn:{partition}:s3:::sesame-inbound-*"), format!("arn:{partition}:s3:::sesame-inbound-*/*")],
                "Action": [
                    "s3:CreateBucket",
                    "s3:PutBucketPublicAccessBlock",
                    "s3:PutBucketPolicy",
                    "s3:PutLifecycleConfiguration",
                    "s3:GetObject",
                    "s3:DeleteObject",
                ],
            },
            { "Sid": "SesameWhoAmI", "Effect": "Allow", "Resource": "*", "Action": "sts:GetCallerIdentity" },
        ],
    })
}

/// Bumped when the policy changes; connections made from an older version are offered "Update permissions".
pub const TEMPLATE_VERSION: i32 = 3;

pub fn template_name() -> String {
    format!("sesame-role-v{TEMPLATE_VERSION}.yaml")
}

/// One template serves every customer: quick-create links fill in the parameters, while a downloaded copy
/// carries them as defaults. `principal` is this server's role, so only Sesame's own credentials (with the
/// external ID) can assume the customer's role, never the rest of the server's AWS account. Without a callback
/// topic the stack only outputs the role ARN, to paste into Sesame.
pub fn cloudformation_template(partition: &str, principal: &str, external_id: &str, callback_topic: &str) -> String {
    let policy = serde_json::to_string_pretty(&policy(partition))
        .unwrap_or_default()
        .replace('\n', "\n            ");

    format!(
        r#"AWSTemplateFormatVersion: "2010-09-09"
Description: Role that lets Sesame manage Amazon SES in this account (template v{TEMPLATE_VERSION}).
Parameters:
  SesamePrincipal:
    Type: String
    Default: "{principal}"
    Description: The IAM role Sesame runs as.
  ExternalId:
    Type: String
    Default: "{external_id}"
    Description: The external ID Sesame gave this connection.
  CallbackTopic:
    Type: String
    Default: "{callback_topic}"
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
            {policy}
  SesameConnection:
    Type: Custom::SesameConnection
    Condition: HasCallback
    Properties:
      ServiceToken: !Ref CallbackTopic
      RoleArn: !GetAtt SesameAccessRole.Arn
      AccountId: !Ref AWS::AccountId
      ExternalId: !Ref ExternalId
      TemplateVersion: "{TEMPLATE_VERSION}"
Outputs:
  RoleArn:
    Value: !GetAtt SesameAccessRole.Arn
"#
    )
}

/// STS reports an assumed role as its session (`arn:<partition>:sts::<account>:assumed-role/<name>/<session>`),
/// but a trust policy must name the role itself.
pub fn principal_arn(caller_arn: &str) -> String {
    let mut parts = caller_arn.splitn(6, ':');
    let (Some("arn"), Some(partition), Some("sts"), Some(_), Some(account), Some(resource)) = (
        parts.next(),
        parts.next(),
        parts.next(),
        parts.next(),
        parts.next(),
        parts.next(),
    ) else {
        return caller_arn.to_owned();
    };
    let Some(role) = resource.strip_prefix("assumed-role/") else {
        return caller_arn.to_owned();
    };
    let name = role.split('/').next().unwrap_or(role);

    format!("arn:{partition}:iam::{account}:role/{name}")
}

pub fn partition(arn: &str) -> &str {
    arn.split(':')
        .nth(1)
        .filter(|partition| !partition.is_empty())
        .unwrap_or("aws")
}
