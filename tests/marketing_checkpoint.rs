use app::actions::{audience, pacer};
use app::http::handlers::campaigns::{self, launches};
use app::http::handlers::templates::{self, approvals};
use app::http::handlers::{contact_lists, dashboard};
use app::models::{
    ApiKey, Campaign, CampaignStatus, ContactStatus, EmailEvent, EventType, MemberStatus, Role, Scope, Workspace,
};
use app::services::aws::FakeAws;
use app::testing::{member, verified_domain};
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

const PEOPLE: [&str; 4] = [
    "ana@example.com",
    "bo+bounce@example.com",
    "cy+complaint@example.com",
    "fay@example.com",
];

async fn launch(
    app: &Application,
    owner: &app::models::User,
    workspace: &Workspace,
    name: &str,
) -> laravel::Result<Campaign> {
    let list = workspace.contact_lists().first_or_fail().await?;
    let template = workspace.templates().first_or_fail().await?;
    app.post(route!(campaigns::store, workspace)?)
        .acting_as(owner)
        .json(json!({
            "name": name,
            "list_id": list.id,
            "from_address": "news@acme.io",
            "template_version_id": template.approved_version_id,
        }))
        .await
        .assert_redirect();
    let campaign = Campaign::first_where(Campaign::name.eq(name)).await?.unwrap();
    app.post(route!(launches::store, workspace, &campaign)?)
        .acting_as(owner)
        .await
        .assert_redirect();

    Campaign::find_or_fail(campaign.id).await
}

/// Phase 5's checkpoint: a campaign to a confirmed list completes, and unsubscribes and bounces are reflected.
#[laravel::test]
async fn a_campaign_to_a_confirmed_list_completes_and_its_fallout_is_reflected(
    app: Application,
) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (owner, workspace) = member(Role::Owner).await?;
    verified_domain(&workspace, "acme.io").await?;
    let (_, key) = ApiKey::issue(&workspace, "Signup form", Scope::Full, &owner).await?;

    app.post(route!(contact_lists::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "name": "News", "double_opt_in": true, "from_address": "news@acme.io" }))
        .await
        .assert_redirect();
    let list = workspace.contact_lists().first_or_fail().await?;
    for email in PEOPLE {
        app.post(format!("/v1/lists/{}/contacts", list.id))
            .token(&key)
            .json(json!({ "email": email }))
            .await
            .assert_json_path("status", "pending");
        let contact = workspace
            .contacts()
            .filter(app::models::Contact::email.eq(email))
            .first_or_fail()
            .await?;
        app.post(&audience::confirmation_url(&contact, &list)?)
            .await
            .assert_redirect();
    }
    assert_eq!(
        list.contacts()
            .joined()
            .get()
            .await?
            .iter()
            .filter(|c| c.join.status == MemberStatus::Subscribed)
            .count(),
        4
    );

    app.post(route!(templates::store, &workspace)?)
        .acting_as(&owner)
        .json(json!({ "name": "December news", "kind": "marketing" }))
        .await
        .assert_redirect();
    let template = workspace.templates().first_or_fail().await?;
    app.post(route!(approvals::store, &workspace, &template)?)
        .acting_as(&owner)
        .json(json!({ "version_id": template.draft_version_id }))
        .await
        .assert_redirect();

    let campaign = launch(&app, &owner, &workspace, "December").await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Sending, 4));
    pacer::pace().await?;
    app.tick("ses.ingest").await?;

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.sent), (CampaignStatus::Completed, 4));
    let events = EmailEvent::query()
        .filter(EmailEvent::campaign_id.eq(campaign.id))
        .get()
        .await?;
    assert_eq!(events.len(), 8);
    assert!(events.iter().all(|event| event.campaign_recipient_id.is_some()));
    app.get(route!(campaigns::show, &workspace, &campaign)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .has_count("events", 4);
    let status_of = async |email: &str| -> laravel::Result<ContactStatus> {
        Ok(workspace
            .contacts()
            .filter(app::models::Contact::email.eq(email))
            .first_or_fail()
            .await?
            .status)
    };
    assert_eq!(status_of("bo+bounce@example.com").await?, ContactStatus::Bounced);
    assert_eq!(status_of("cy+complaint@example.com").await?, ContactStatus::Complained);
    assert_eq!(workspace.suppressions().count().await?, 2);
    assert!(events.iter().any(|event| event.event_type == EventType::Bounce));

    let sent = app.resolve::<FakeAws>().await.sent();
    let to_ana = sent.iter().find(|email| email.to[0] == "ana@example.com").unwrap();
    let unsubscribe = to_ana.headers[0].1.trim_matches(['<', '>']).to_owned();
    app.post(&unsubscribe)
        .body("List-Unsubscribe=One-Click")
        .await
        .assert_ok();

    let again = launch(&app, &owner, &workspace, "January").await?;
    assert_eq!(again.total, 1);
    pacer::pace().await?;
    assert_eq!(
        app.resolve::<FakeAws>().await.sent().last().unwrap().to,
        ["fay@example.com"]
    );
    app.get(route!(dashboard::show, &workspace)?)
        .acting_as(&owner)
        .await
        .assert_inertia()
        .has_count("sending", 0);

    Ok(())
}
