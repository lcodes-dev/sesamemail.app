use app::http::handlers::aws_connections;
use app::models::{
    AwsConnection, ConnectionRegion, ConnectionStatus, CredentialMode, Membership, ProvisionStep, RegionStatus, Role,
    User, WiringStatus, Workspace,
};
use app::services::aws::FakeAws;
use app::workflows::ConnectAws;
use laravel::Application;
use laravel::model::create;
use laravel::testing::prelude::*;
use laravel::workflow;
use serde_json::{Value, json};

async fn member(role: Role) -> laravel::Result<(User, Workspace)> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().create().await?;
    Membership::factory()
        .role(role)
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    Ok((user, workspace))
}

fn role_form(regions: &[&str]) -> Value {
    json!({
        "method": "assume_role",
        "role_arn": "arn:aws:iam::123456789012:role/SesameAccess",
        "regions": regions,
    })
}

fn multi_region_app() -> Application {
    app::testing::configure()
        .with_envs([("SES_REGIONS", "eu-west-1,us-east-1")])
        .create()
}

#[laravel::test]
async fn owners_see_every_connection_method(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("aws_connections/Create")
        .equals("methods.assume_role", true)
        .equals("methods.static", true)
        .equals("methods.workload", true)
        .equals("workload_account", "123456789012")
        .equals("regions", json!(["eu-west-1"]))
        .equals("selected", json!(["eu-west-1"]))
        .satisfies("external_id", |id: String| id.starts_with("sesame-"));

    Ok(())
}

#[laravel::test]
async fn roles_need_this_servers_own_credentials(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    app.resolve::<FakeAws>().await.without_workload_credentials();

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("methods.assume_role", false)
        .equals("methods.workload", false)
        .equals("workload_account", Value::Null);

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(role_form(&["eu-west-1"]))
        .await
        .assert_unprocessable()
        .assert_invalid(&["method"]);

    Ok(())
}

#[laravel::test]
async fn developers_cannot_connect_aws(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Developer).await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_forbidden();
    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(role_form(&["eu-west-1"]))
        .await
        .assert_forbidden();

    assert!(!AwsConnection::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn tenant_workspaces_have_no_aws_connection(app: Application) -> laravel::Result<()> {
    let user = User::factory().create().await?;
    let workspace = Workspace::factory().tenant().create().await?;
    Membership::factory()
        .for_(Membership::user, &user)
        .for_(Membership::workspace, &workspace)
        .create()
        .await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test(app = multi_region_app)]
async fn saving_a_role_starts_the_access_check(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;

    let page = app
        .get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await;
    let external_id = page
        .assert_inertia()
        .prop("external_id")
        .unwrap()
        .as_str()
        .unwrap()
        .to_owned();

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .with_cookies_from(&page)
        .json(role_form(&["eu-west-1", "us-east-1"]))
        .await
        .assert_redirect();

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.status, ConnectionStatus::Pending);
    assert_eq!(connection.credential_mode, CredentialMode::AssumeRole);
    assert_eq!(
        connection.role_arn.as_deref(),
        Some("arn:aws:iam::123456789012:role/SesameAccess")
    );
    assert_eq!(
        connection.external_id.as_deref().map(String::as_str),
        Some(external_id.as_str())
    );

    workflows.assert_started_where::<ConnectAws>(|run| {
        run.connection_id == connection.id && run.regions == ["eu-west-1", "us-east-1"]
    });

    Ok(())
}

#[laravel::test]
async fn the_log_page_shows_each_step(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Viewer).await?;
    let connection = create!(AwsConnection::factory() { workspace_id: Some(workspace.id) }).await?;
    ProvisionStep::track(connection.subject(), "sts:GetCallerIdentity", async { Ok(()) }, |_| {
        Some("account 123456789012".to_owned())
    })
    .await?;

    app.get(route!(aws_connections::show, &workspace, &connection)?)
        .acting_as(&user)
        .await
        .assert_ok()
        .assert_inertia()
        .component("aws_connections/Show")
        .equals("connection.status", "pending")
        .has_count("steps", 1)
        .first("steps", |step| {
            step.equals("label", "sts:GetCallerIdentity")
                .equals("status", "ok")
                .equals("detail", "account 123456789012")
                .etc()
        });

    Ok(())
}

#[laravel::test]
async fn access_keys_are_stored_encrypted(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let (user, workspace) = member(Role::Admin).await?;

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(json!({
            "method": "static",
            "access_key_id": "AKIAXQ4Z7N2PLKD3F6WE",
            "secret_access_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
            "regions": ["eu-west-1"],
        }))
        .await
        .assert_redirect();

    let connection = AwsConnection::of_workspace(&workspace).await?.unwrap();
    assert_eq!(connection.credential_mode, CredentialMode::Static);
    assert_eq!(
        connection.secret_access_key.as_deref().map(String::as_str),
        Some("wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")
    );
    assert!(connection.external_id.is_none());
    assert!(!format!("{connection:?}").contains("EXAMPLEKEY"));

    let stored: String = laravel::db::table("aws_connections")
        .value("secret_access_key")
        .await?
        .unwrap();
    assert!(!stored.contains("EXAMPLEKEY"));

    Ok(())
}

fn saas_app() -> Application {
    app::testing::configure().with_envs([("SAAS_ENABLED", "true")]).create()
}

#[laravel::test(app = saas_app)]
async fn saas_workspaces_must_use_a_role(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("methods.assume_role", true)
        .equals("methods.static", false)
        .equals("methods.workload", false);

    for method in ["static", "workload"] {
        app.post(route!(aws_connections::store, &workspace)?)
            .acting_as(&user)
            .json(json!({
                "method": method,
                "access_key_id": "AKIAXQ4Z7N2PLKD3F6WE",
                "secret_access_key": "secret",
                "regions": ["eu-west-1"],
            }))
            .await
            .assert_unprocessable()
            .assert_invalid(&["method"]);
    }

    Ok(())
}

fn no_static_keys_app() -> Application {
    app::testing::configure()
        .with_envs([("ALLOW_STATIC_KEYS", "false")])
        .create()
}

#[laravel::test(app = no_static_keys_app)]
async fn static_keys_can_be_turned_off(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.get(route!(aws_connections::create, &workspace)?)
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("methods.static", false);

    Ok(())
}

#[laravel::test]
async fn only_offered_regions_can_be_chosen(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(role_form(&["ap-south-1"]))
        .await
        .assert_unprocessable()
        .assert_invalid(&["regions"]);

    Ok(())
}

#[laravel::test]
async fn reconnecting_replaces_the_credentials(app: Application) -> laravel::Result<()> {
    let workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;

    for form in [
        role_form(&["eu-west-1"]),
        json!({ "method": "workload", "regions": ["eu-west-1"] }),
    ] {
        app.post(route!(aws_connections::store, &workspace)?)
            .acting_as(&user)
            .json(form)
            .await
            .assert_redirect();
    }

    let connections = AwsConnection::query().get().await?;
    assert_eq!(connections.len(), 1);
    assert!(connections[0].account_id.is_none());
    assert_eq!(connections[0].credential_mode, CredentialMode::Workload);
    assert_eq!(connections[0].credential_version, 2);
    assert!(connections[0].role_arn.is_none());
    workflows.assert_started_times::<ConnectAws>(2);

    Ok(())
}

#[laravel::test]
async fn other_workspaces_connections_are_not_found(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let other = AwsConnection::factory().create().await?;

    app.get(route!(aws_connections::show, &workspace, &other)?)
        .acting_as(&user)
        .await
        .assert_not_found();

    Ok(())
}

#[laravel::test(app = multi_region_app)]
async fn deselected_regions_are_dropped(app: Application) -> laravel::Result<()> {
    let _workflows = workflow::fake();
    let (user, workspace) = member(Role::Owner).await?;
    let connection = create!(AwsConnection::factory() { workspace_id: Some(workspace.id) }).await?;
    for region in ["eu-west-1", "us-east-1"] {
        create!(ConnectionRegion {
            aws_connection_id: connection.id,
            region: region,
            status: RegionStatus::Sandbox,
            wiring_status: WiringStatus::Failed,
        })
        .await?;
    }

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(role_form(&["eu-west-1"]))
        .await
        .assert_redirect();

    let regions: Vec<String> = connection
        .regions()
        .get()
        .await?
        .into_iter()
        .map(|r| r.region)
        .collect();
    assert_eq!(regions, ["eu-west-1"]);

    Ok(())
}

#[laravel::test(app = multi_region_app)]
async fn regions_with_domains_cannot_be_dropped(app: Application) -> laravel::Result<()> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = app::testing::sending_region(&workspace, "eu-west-1").await?;
    app::testing::identity(&region, app::models::IdentityKind::Domain, "acme.io").await?;

    app.post(route!(aws_connections::store, &workspace)?)
        .acting_as(&user)
        .json(role_form(&["us-east-1"]))
        .await
        .assert_unprocessable()
        .assert_invalid(&["regions"]);

    Ok(())
}
