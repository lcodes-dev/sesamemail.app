use app::services::aws::FakeAws;
use app::services::aws::iam::{policy, principal_arn};
use laravel::Application;
use laravel::testing::prelude::*;

#[laravel::test]
async fn the_iam_policy_lists_what_sesame_calls(app: Application) {
    let response = app.get("/aws/iam-policy.json").await;
    response.assert_ok();

    let policy: serde_json::Value = serde_json::from_str(&response.text()).unwrap();
    let actions = policy["Statement"][0]["Action"].as_array().unwrap();
    assert!(actions.iter().any(|action| action == "ses:CreateConfigurationSet"));
    assert!(actions.iter().any(|action| action == "ses:SendBulkEmail"));
    assert!(!actions.iter().any(|action| action == "ses:CreateTenant"));
}

#[laravel::test]
async fn the_template_trusts_this_servers_role_with_the_external_id(app: Application) {
    let response = app.get("/aws/cloudformation.yaml?external_id=sesame-abc123").await;
    response.assert_ok();

    let template = response.text();
    assert!(template.contains(r#"Default: "arn:aws:iam::123456789012:role/sesame""#));
    assert!(template.contains(r#"Default: "sesame-abc123""#));
    assert!(template.contains("sts:ExternalId: !Ref ExternalId"));
    assert!(template.contains("\"ses:GetAccount\""));
    assert!(template.contains("CallbackTopic:\n    Type: String\n    Default: \"\""));
    assert!(!template.contains("NoEcho"));
}

#[laravel::test]
async fn the_template_needs_a_wellformed_external_id(app: Application) {
    app.get("/aws/cloudformation.yaml?external_id=%22%0Aevil")
        .await
        .assert_status(400);
    app.get("/aws/cloudformation.yaml").await.assert_status(400);
}

#[laravel::test]
async fn the_template_needs_server_credentials(app: Application) {
    app.resolve::<FakeAws>().await.without_workload_credentials();

    app.get("/aws/cloudformation.yaml?external_id=sesame-abc123")
        .await
        .assert_not_found();
}

#[test]
fn assumed_role_sessions_become_their_role() {
    assert_eq!(
        principal_arn("arn:aws:sts::123456789012:assumed-role/sesame-task/1a2b3c"),
        "arn:aws:iam::123456789012:role/sesame-task"
    );
    assert_eq!(
        principal_arn("arn:aws-us-gov:sts::123456789012:assumed-role/sesame/i-abc"),
        "arn:aws-us-gov:iam::123456789012:role/sesame"
    );
    assert_eq!(
        principal_arn("arn:aws:iam::123456789012:user/ci"),
        "arn:aws:iam::123456789012:user/ci"
    );
}

#[test]
fn the_policy_uses_the_callers_partition() {
    assert_eq!(
        policy("aws-us-gov")["Statement"][1]["Resource"],
        "arn:aws-us-gov:sns:*:*:sesame-*"
    );
}
