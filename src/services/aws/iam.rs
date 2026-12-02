use serde_json::{Value, json};

const SES_ACTIONS: [&str; 18] = [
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
            { "Sid": "SesameWhoAmI", "Effect": "Allow", "Resource": "*", "Action": "sts:GetCallerIdentity" },
        ],
    })
}

/// `principal` is this server's role, so only Sesame's own credentials (with the external ID) can assume the
/// customer's role, never the rest of the server's AWS account.
pub fn cloudformation_template(principal: &str, external_id: &str) -> String {
    let policy = serde_json::to_string_pretty(&policy(partition(principal)))
        .unwrap_or_default()
        .replace('\n', "\n            ");

    format!(
        r#"AWSTemplateFormatVersion: "2010-09-09"
Description: Role that lets Sesame manage Amazon SES in this account.
Parameters:
  SesamePrincipal:
    Type: String
    Default: "{principal}"
    Description: The IAM role Sesame runs as.
  ExternalId:
    Type: String
    Default: "{external_id}"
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
            {policy}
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
