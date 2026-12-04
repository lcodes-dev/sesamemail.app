use app::actions::audience::{self, Consent, NewMember};
use app::actions::{campaigns, templates};
use app::http::handlers::campaigns::{self as campaign_pages, launches};
use app::models::{
    Campaign, CampaignRecipient, CampaignStatus, ConsentKind, Contact, ContactList, ContactStatus, Identity,
    IdentityStatus, Membership, RecipientStatus, Role, Suppression, SuppressionReason, Template, TemplateKind,
    TemplateVersion, User, VersionSource, Workspace,
};
use app::testing::{member, verified_domain};
use laravel::model::{create, update};
use laravel::queue;
use laravel::testing::prelude::*;
use serde_json::json;

struct Setup {
    owner: User,
    workspace: Workspace,
    sender: Identity,
    list: ContactList,
    version: TemplateVersion,
}

async fn join(list: &ContactList, email: &str) -> laravel::Result<Contact> {
    let member = NewMember {
        email: email.into(),
        name: None,
        attributes: Default::default(),
    };
    let (contact, _) = audience::subscribe(list, member, Consent::new(ConsentKind::Api, true)).await?;

    Ok(contact)
}

/// A list where only ana and fay can receive: bo hasn't confirmed, cy left, dee bounced and eve is suppressed.
async fn setup() -> laravel::Result<Setup> {
    let (owner, workspace) = member(Role::Owner).await?;
    let sender = verified_domain(&workspace, "acme.io").await?;
    let list = create!(ContactList {
        workspace_id: workspace.id,
        name: "News",
        double_opt_in: true,
        from_address: Some("news@acme.io"),
    })
    .await?;
    let _queue = queue::fake();
    let bo = NewMember {
        email: "bo@example.com".into(),
        name: None,
        attributes: Default::default(),
    };
    audience::subscribe(&list, bo, Consent::new(ConsentKind::Api, false)).await?;
    for email in ["ana@example.com", "fay@example.com", "eve@example.com"] {
        join(&list, email).await?;
    }
    let mut dee = join(&list, "dee@example.com").await?;
    update!(dee {
        status: ContactStatus::Bounced
    })
    .await?;
    let cy = join(&list, "cy@example.com").await?;
    audience::unsubscribe(&list, &cy, Consent::new(ConsentKind::Unsubscribed, true)).await?;
    Suppression::add(workspace.id, "eve@example.com", SuppressionReason::Manual, "test", None).await?;

    let mut template = create!(Template {
        workspace_id: workspace.id,
        name: "Spring",
        slug: "spring",
        kind: TemplateKind::Marketing,
    })
    .await?;
    let draft = templates::Draft {
        subject: "Spring is here".into(),
        html: "<p>Hi {{ first_name }}</p><a href=\"{{ unsubscribe_url }}\">Leave</a>".into(),
        text: None,
        note: None,
    };
    let version = templates::save(&mut template, draft, VersionSource::Ui, None).await?;
    templates::approve(&mut template, &version, &owner).await?;

    Ok(Setup {
        owner,
        workspace,
        sender,
        list,
        version,
    })
}

fn wizard(setup: &Setup) -> serde_json::Value {
    json!({
        "name": "Spring sale",
        "list_id": setup.list.id,
        "from_address": "News@Acme.io",
        "template_version_id": setup.version.id,
    })
}

async fn draft(setup: &Setup) -> laravel::Result<Campaign> {
    create!(Campaign {
        workspace_id: setup.workspace.id,
        name: "Spring sale",
        status: CampaignStatus::Draft,
        list_id: setup.list.id,
        template_version_id: setup.version.id,
        from_address: "news@acme.io",
        identity_id: Some(setup.sender.id),
        region: setup.sender.region.clone(),
    })
    .await
}

#[laravel::test]
async fn developers_draft_campaigns_and_campaign_managers_launch_them(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let developer = User::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &developer)
        .for_(Membership::workspace, &setup.workspace)
        .create()
        .await?;

    app.post(route!(campaign_pages::store, &setup.workspace)?)
        .acting_as(&developer)
        .json(wizard(&setup))
        .await
        .assert_redirect();
    let campaign = setup.workspace.campaigns().first_or_fail().await?;
    assert_eq!(
        (campaign.status, campaign.from_address.as_str(), campaign.identity_id),
        (CampaignStatus::Draft, "news@acme.io", Some(setup.sender.id))
    );

    app.post(route!(launches::store, &setup.workspace, &campaign)?)
        .acting_as(&developer)
        .await
        .assert_forbidden();
    app.post(route!(launches::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Sending, 2));
    assert!(campaign.started_at.is_some());
    let mut emails = campaign.recipients().pluck(CampaignRecipient::email).await?;
    emails.sort();
    assert_eq!(emails, ["ana@example.com", "fay@example.com"]);
    app.get(route!(campaign_pages::index, &setup.workspace)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .component("campaigns/Index")
        .has_count("campaigns", 1)
        .has_count("emails", 1)
        .equals("campaigns.0.total", 2);
    app.get(route!(campaign_pages::show, &setup.workspace, &campaign)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .component("campaigns/Show")
        .equals("recipients.0.count", 2)
        .equals("can_launch", false);
    assert!(
        campaign
            .recipients()
            .get()
            .await?
            .iter()
            .all(|recipient| recipient.status == RecipientStatus::Queued && recipient.next_attempt_at.is_some())
    );

    app.post(route!(launches::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .json(json!({}))
        .await
        .assert_invalid(&["campaign"]);
    let mut again = campaign.clone();
    campaigns::start(&mut again, &setup.sender).await?;
    assert_eq!(campaign.recipients().count().await?, 2);

    Ok(())
}

#[laravel::test]
async fn the_wizard_only_takes_verified_senders_and_approved_emails(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let (_, other) = member(Role::Owner).await?;
    let theirs = create!(ContactList {
        workspace_id: other.id,
        name: "Theirs",
        double_opt_in: false,
    })
    .await?;
    let mut template = Template::query().first_or_fail().await?;
    let unapproved = templates::save(
        &mut template,
        templates::Draft {
            subject: "New".into(),
            html: "<a href=\"{{ unsubscribe_url }}\">Leave</a>".into(),
            text: None,
            note: None,
        },
        VersionSource::Ui,
        None,
    )
    .await?;
    let store = route!(campaign_pages::store, &setup.workspace)?;
    let with = |key: &str, value: serde_json::Value| {
        let mut form = wizard(&setup);
        form[key] = value;
        form
    };

    for (field, form) in [
        ("from_address", with("from_address", json!("news@elsewhere.io"))),
        ("template_version_id", with("template_version_id", json!(unapproved.id))),
        ("list_id", with("list_id", json!(theirs.id))),
        ("scheduled_at", with("scheduled_at", json!("2020-01-01T00:00:00Z"))),
    ] {
        app.post(&store)
            .acting_as(&setup.owner)
            .json(form)
            .await
            .assert_invalid(&[field]);
    }
    assert!(!Campaign::query().exists().await?);

    Ok(())
}

#[laravel::test]
async fn scheduled_campaigns_start_when_their_time_comes(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let mut campaign = draft(&setup).await?;
    update!(campaign {
        scheduled_at: Some(laravel::now().timestamp() + 1.hours()),
    })
    .await?;

    app.post(route!(launches::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    campaigns::launch_due().await?;
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Scheduled, 0));

    app.travel(2.hours());
    campaigns::launch_due().await?;
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Sending, 2));

    Ok(())
}

#[laravel::test]
async fn a_scheduled_campaign_whose_sender_lapsed_pauses(app: Application) -> laravel::Result<()> {
    let mut setup = setup().await?;
    let mut campaign = draft(&setup).await?;
    update!(campaign {
        status: CampaignStatus::Scheduled,
        scheduled_at: Some(laravel::now().timestamp() + 1.minutes()),
    })
    .await?;
    update!(setup.sender { status: IdentityStatus::Failed }).await?;

    app.travel(2.minutes());
    campaigns::launch_due().await?;

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Paused, 0));

    Ok(())
}

#[laravel::test]
async fn a_campaign_to_nobody_completes_at_once(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let empty = create!(ContactList {
        workspace_id: setup.workspace.id,
        name: "Empty",
        double_opt_in: false,
    })
    .await?;
    let mut campaign = draft(&setup).await?;
    update!(campaign { list_id: empty.id }).await?;

    app.post(route!(launches::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Completed, 0));

    Ok(())
}
