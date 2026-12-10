use app::http::handlers::{aws_connections, inboxes, settings};
use app::models::{
    AwsConnection, ConnectionStatus, CredentialMode, IdentityKind, IdentityStatus, Inbox, Role, Workspace,
};
use app::onboarding::TOPIC;
use app::services::aws::{FakeAws, iam};
use app::testing::{fast_control_plane, member};
use app::workflows::ConnectAws;
use laravel::Application;
use laravel::http::client;
use laravel::model::update;
use laravel::storage;
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::{Value, json};

const STACK_ID: &str = "arn:aws:cloudformation:us-east-1:123456789012:stack/Sesame-acme/0b1c2d3e";
const ROLE_ARN: &str = "arn:aws:iam::123456789012:role/SesameAccess-0b1c2d3e";
const RESPONSE_URL: &str = "https://cloudformation-custom-resource-response-useast1.s3.amazonaws.com/answer";

fn onboarding_app() -> Application {
    app::testing::configure()
        .with_envs([
            ("AWS_TEMPLATE_BUCKET", "sesame-templates"),
            ("SES_REGIONS", "eu-west-1,us-east-1"),
        ])
        .create()
}

/// What CloudFormation posts when a customer's stack creates, updates or deletes the connection resource.
fn stack_request(request_type: &str, external_id: &str) -> Value {
    json!({
        "RequestType": request_type,
        "ResponseURL": RESPONSE_URL,
        "StackId": STACK_ID,
        "RequestId": format!("request-{request_type}"),
        "LogicalResourceId": "SesameConnection",
        "PhysicalResourceId": (request_type != "Create").then_some(ROLE_ARN),
        "ResourceProperties": {
            "ServiceToken": "arn:aws:sns:us-east-1:123456789012:sesame-onboarding",
            "RoleArn": ROLE_ARN,
            "AccountId": "123456789012",
            "ExternalId": external_id,
            "TemplateVersion": iam::TEMPLATE_VERSION.to_string(),
        },
    })
}

/// Runs the connection checks the callback started, as the queue worker would.
async fn finish(app: &Application, workflows: &workflow::WorkflowFake) {
    for connect in workflows.started::<ConnectAws>() {
        app.workflow(connect).await.assert_completed();
    }
}

async fn post_stack(app: &Application, request: &Value) -> laravel::Result<()> {
    app.resolve::<FakeAws>().await.deliver("us-east-1", TOPIC, request);
    app.tick("onboarding.ingest").await
}

/// Opens the console link in us-east-1, as the Connect AWS page does, and returns the external ID it carries.
async fn launch(app: &Application) -> laravel::Result<(app::models::User, Workspace, String)> {
    let (user, workspace) = member(Role::Owner).await?;
    app.post(format!("{}/stacks", route!(aws_connections::store, &workspace)?))
        .acting_as(&user)
        .json(json!({ "region": "us-east-1" }))
        .await
        .assert_redirect();
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    let external_id = connection.external_id.as_deref().unwrap().to_string();

    Ok((user, workspace, external_id))
}

fn answers(http: &client::HttpFake) -> Vec<Value> {
    http.sent()
        .iter()
        .filter(|request| request.url() == RESPONSE_URL)
        .map(|request| {
            assert_eq!(request.header("content-type").unwrap_or_default(), "");
            serde_json::from_slice(request.body()).unwrap()
        })
        .collect()
}

#[laravel::test(app = onboarding_app)]
async fn the_console_link_prefills_the_stack(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    let page = app
        .get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await;
    let page = page.assert_inertia();
    let external_id = page.prop("external_id").unwrap().as_str().unwrap().to_owned();
    page.equals("stack.region", "eu-west-1");
    let links = page.prop("stack.links").unwrap().as_array().unwrap().clone();
    assert_eq!(links.len(), 2);
    let link = links.iter().find(|link| link["region"] == "us-east-1").unwrap()["launch_url"]
        .as_str()
        .unwrap()
        .to_owned();

    let (console, review) = link.split_once("#/stacks/create/review?").unwrap();
    assert_eq!(
        console,
        "https://us-east-1.console.aws.amazon.com/cloudformation/home?region=us-east-1"
    );
    let params: Vec<(String, String)> = form_urlencoded::parse(review.as_bytes()).into_owned().collect();
    let param = |name: &str| {
        params
            .iter()
            .find(|(key, _)| key == name)
            .map(|(_, value)| value.as_str())
    };
    assert_eq!(
        param("templateURL"),
        Some(
            format!(
                "https://sesame-templates.s3.us-east-1.amazonaws.com/{}",
                iam::template_name()
            )
            .as_str()
        )
    );
    let attempt = &external_id[external_id.len() - 6..];
    assert_eq!(
        param("stackName"),
        Some(format!("Sesame-{}-{attempt}", workspace.slug).as_str())
    );
    assert_eq!(
        param("param_SesamePrincipal"),
        Some("arn:aws:iam::123456789012:role/sesame")
    );
    assert_eq!(param("param_ExternalId"), Some(external_id.as_str()));
    assert_eq!(
        param("param_CallbackTopic"),
        Some("arn:aws:sns:us-east-1:123456789012:sesame-onboarding")
    );

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn a_created_stack_connects_the_workspace(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let http = client::fake();
    let (user, workspace, external_id) = launch(&app).await?;

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert!(connection.awaiting_stack());
    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("connection.status", "pending")
        .equals("stack.link_expired", false);

    post_stack(&app, &stack_request("Create", &external_id)).await?;
    finish(&app, &workflows).await;

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.status, ConnectionStatus::Ready);
    assert_eq!(connection.role_arn.as_deref(), Some(ROLE_ARN));
    assert_eq!(connection.stack_id.as_deref(), Some(STACK_ID));
    assert_eq!(connection.template_version, Some(iam::TEMPLATE_VERSION));

    let [answer] = answers(&http).try_into().unwrap();
    assert_eq!(answer["Status"], "SUCCESS");
    assert_eq!(answer["PhysicalResourceId"], ROLE_ARN);
    assert_eq!(answer["RequestId"], "request-Create");
    assert_eq!(answer["StackId"], STACK_ID);

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn a_repeated_delivery_is_answered_again_without_reconnecting(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let http = client::fake();
    let (_, workspace, external_id) = launch(&app).await?;
    let request = stack_request("Create", &external_id);

    post_stack(&app, &request).await?;
    finish(&app, &workflows).await;
    let first = AwsConnection::of_workspace(&workspace).await?.unwrap();
    post_stack(&app, &request).await?;

    workflows.assert_started_times::<ConnectAws>(1);
    let second = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(second.credential_version, first.credential_version);
    assert_eq!(second.status, ConnectionStatus::Ready);
    let statuses: Vec<Value> = answers(&http)
        .into_iter()
        .map(|answer| answer["Status"].clone())
        .collect();
    assert_eq!(statuses, ["SUCCESS", "SUCCESS"]);

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn an_unknown_external_id_fails_the_stack(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    launch(&app).await?;

    post_stack(&app, &stack_request("Create", "sesame-someoneelse")).await?;

    let [answer] = answers(&http).try_into().unwrap();
    assert_eq!(answer["Status"], "FAILED");
    assert_eq!(answer["Reason"], "This link has expired. Start again from Sesame.");

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn a_role_sesame_cannot_assume_fails_the_stack(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let (_, workspace, external_id) = launch(&app).await?;
    app.resolve::<FakeAws>().await.deny("sts:GetCallerIdentity");

    post_stack(&app, &stack_request("Create", &external_id)).await?;

    let [answer] = answers(&http).try_into().unwrap();
    assert_eq!(answer["Status"], "FAILED");
    assert!(
        answer["Reason"]
            .as_str()
            .unwrap()
            .starts_with("Sesame couldn't assume the role")
    );
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.status, ConnectionStatus::Failed);

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn deleting_the_stack_fails_the_connection(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let http = client::fake();
    let (user, workspace, external_id) = launch(&app).await?;
    post_stack(&app, &stack_request("Create", &external_id)).await?;
    finish(&app, &workflows).await;

    post_stack(&app, &stack_request("Delete", &external_id)).await?;

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.status, ConnectionStatus::Failed);
    assert_eq!(answers(&http).last().unwrap()["Status"], "SUCCESS");
    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("problem.detail", "The Sesame role was deleted in AWS.");

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn answers_only_go_to_aws(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let (_, _, external_id) = launch(&app).await?;
    for url in [
        "https://evil.example.com/amazonaws.com",
        "https://evil.example.com#.amazonaws.com",
        "https://evil.example.com@s3.amazonaws.com",
    ] {
        let mut request = stack_request("Create", &external_id);
        request["ResponseURL"] = json!(url);
        post_stack(&app, &request).await?;
    }

    http.assert_nothing_sent();

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn an_expired_link_gets_a_fresh_external_id(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let (user, workspace, old_id) = launch(&app).await?;
    app.travel(25.hours());

    let page = app
        .get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await;
    let page = page.assert_inertia();
    page.equals("stack.link_expired", true);
    let fresh_id = page.prop("external_id").unwrap().as_str().unwrap().to_owned();
    assert_ne!(fresh_id, old_id);

    app.post(format!("{}/stacks", route!(aws_connections::store, &workspace)?))
        .acting_as(&user)
        .json(json!({ "region": "us-east-1" }))
        .await
        .assert_redirect();
    post_stack(&app, &stack_request("Create", &old_id)).await?;

    assert_eq!(answers(&http)[0]["Status"], "FAILED");
    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_ne!(
        connection.external_id.as_deref().map(String::as_str),
        Some(old_id.as_str())
    );

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn the_stack_goes_in_the_region_people_send_from(app: Application) -> laravel::Result<()> {
    let (user, workspace, _) = launch(&app).await?;

    assert_eq!(Workspace::find_or_fail(workspace.id).await?.home_region, "us-east-1");
    app.post(format!("{}/stacks", route!(aws_connections::store, &workspace)?))
        .acting_as(&user)
        .json(json!({ "region": "eu-central-1" }))
        .await
        .assert_invalid(&["region"]);

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn starting_over_makes_a_new_link_and_turns_the_old_stack_away(app: Application) -> laravel::Result<()> {
    let http = client::fake();
    let (user, workspace, old_id) = launch(&app).await?;

    app.delete(format!("{}/stacks", route!(aws_connections::store, &workspace)?))
        .acting_as(&user)
        .await
        .assert_redirect();
    let fresh_id = app
        .get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("connection", Value::Null)
        .prop("external_id")
        .unwrap()
        .as_str()
        .unwrap()
        .to_owned();
    assert_ne!(fresh_id, old_id);

    post_stack(&app, &stack_request("Create", &old_id)).await?;
    assert_eq!(answers(&http)[0]["Status"], "FAILED");

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn an_older_template_offers_to_update_permissions(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let _http = client::fake();
    let (user, workspace, external_id) = launch(&app).await?;
    post_stack(&app, &stack_request("Create", &external_id)).await?;
    finish(&app, &workflows).await;

    let page = || {
        app.get(route!(settings::aws::show, &workspace).unwrap())
            .acting_as(&user)
    };
    page()
        .await
        .assert_inertia()
        .equals("update_permissions_url", Value::Null);

    let mut connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    update!(connection {
        template_version: Some(0)
    })
    .await?;
    page()
        .await
        .assert_inertia()
        .satisfies("update_permissions_url", |url: String| {
            url.starts_with("https://us-east-1.console.aws.amazon.com/cloudformation/home?region=us-east-1#/stacks/update/template?stackId=")
        });

    Ok(())
}

#[laravel::test]
async fn self_hosted_without_a_template_bucket_offers_the_download(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("stack", Value::Null)
        .equals("methods.assume_role", true);
    app.post(format!("{}/stacks", route!(aws_connections::store, &workspace)?))
        .acting_as(&user)
        .json(json!({ "region": "eu-west-1" }))
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn publishing_uploads_the_template_and_opens_the_topic(app: Application) -> laravel::Result<()> {
    let disk = storage::fake("aws_templates")?;

    app.command("aws:publish-template").await.assert_exit_code(0);

    let template = String::from_utf8(disk.get(&iam::template_name()).await?.to_vec()).unwrap();
    assert!(template.contains("Type: Custom::SesameConnection"));
    assert!(template.contains("Default: \"\""));
    let aws = app.resolve::<FakeAws>().await;
    assert_eq!(aws.calls_to("sns:SetTopicAttributes"), 2);
    assert_eq!(aws.calls_to("sns:Subscribe"), 2);

    Ok(())
}

#[laravel::test]
async fn publishing_needs_a_template_bucket(app: Application) {
    app.command("aws:publish-template").await.assert_exit_code(1);
}

#[laravel::test]
async fn the_role_arn_can_still_be_pasted(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let (user, workspace) = member(Role::Owner).await?;

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(json!({ "method": "assume_role", "role_arn": ROLE_ARN }))
        .await
        .assert_redirect();
    finish(&app, &workflows).await;

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.credential_mode, CredentialMode::AssumeRole);
    assert_eq!(connection.status, ConnectionStatus::Ready);

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn settings_ask_for_receiving_permissions_once_an_inbox_needs_them(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let _http = client::fake();
    let (user, workspace, external_id) = launch(&app).await?;
    post_stack(&app, &stack_request("Create", &external_id)).await?;
    finish(&app, &workflows).await;
    let mut connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    update!(connection {
        template_version: Some(2)
    })
    .await?;
    let page = || app.get(route!(settings::show, &workspace).unwrap()).acting_as(&user);

    page().await.assert_inertia().equals("receiving_update", Value::Null);

    let region = workspace.regions().first_or_fail().await?;
    let mut sub_domain = app::testing::identity(&region, IdentityKind::Domain, "in.acme.io").await?;
    update!(sub_domain { receiving: true }).await?;
    page()
        .await
        .assert_inertia()
        .equals("receiving_update.domain", "in.acme.io")
        .satisfies("receiving_update.url", |url: String| {
            url.contains("/stacks/update/template?")
        });

    Ok(())
}

#[laravel::test(app = onboarding_app)]
async fn inboxes_wait_for_receiving_permissions(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    fast_control_plane().await?;
    let _http = client::fake();
    let (user, workspace, external_id) = launch(&app).await?;
    post_stack(&app, &stack_request("Create", &external_id)).await?;
    finish(&app, &workflows).await;
    let mut connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    update!(connection {
        template_version: Some(2)
    })
    .await?;
    let region = workspace.regions().first_or_fail().await?;
    let mut domain = app::testing::identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;

    app.get(route!(inboxes::index, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .satisfies("update_permissions_url", |url: String| {
            url.contains("/stacks/update/template?")
        });
    app.post(route!(inboxes::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "name": "Support",
            "local_part": "support",
            "identity_id": domain.id,
            "forwarded": true,
            "auto_reply": false,
        }))
        .await
        .assert_invalid(&["identity_id"]);
    assert_eq!(Inbox::query().count().await?, 0);

    Ok(())
}
