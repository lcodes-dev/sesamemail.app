use app::actions::audience::{self, Consent, NewMember};
use app::actions::{campaigns, pacer, templates};
use app::http::handlers::campaigns::{self as campaign_pages, cancellations, discards, launches, pause, retries};
use app::http::handlers::{dashboard, identities};
use app::models::{
    BillingSubscription, Campaign, CampaignRecipient, CampaignStatus, ConsentKind, Contact, ContactList, ContactStatus,
    Identity, IdentityStatus, Inbox, Interval, Membership, Origin, Plan, RecipientStatus, Role, SendingStatus,
    SubscriptionStatus, Suppression, SuppressionReason, Template, TemplateKind, TemplateVersion, User, Workspace,
};
use app::services::aws::FakeAws;
use app::testing::{member, verified_domain};
use laravel::Application;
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
    Suppression::add(
        workspace.id,
        "eve@example.com",
        SuppressionReason::Manual,
        "test",
        Origin::default(),
    )
    .await?;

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
    let version = templates::save(&mut template, draft, None).await?;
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
async fn campaign_managers_draft_and_launch_campaigns_and_developers_only_look(
    app: Application,
) -> laravel::Result<()> {
    let setup = setup().await?;
    let developer = User::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &developer)
        .for_(Membership::workspace, &setup.workspace)
        .create()
        .await?;
    let manager = User::factory().create().await?;
    Membership::factory()
        .role(Role::CampaignManager)
        .for_(Membership::user, &manager)
        .for_(Membership::workspace, &setup.workspace)
        .create()
        .await?;

    app.post(route!(campaign_pages::store, &setup.workspace)?)
        .acting_as(&developer)
        .json(wizard(&setup))
        .await
        .assert_forbidden();
    app.post(route!(campaign_pages::store, &setup.workspace)?)
        .acting_as(&manager)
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
        .acting_as(&manager)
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
        .equals("lists.0.subscribed", 2)
        .equals("can_manage", false)
        .equals("campaigns.0.total", 2);
    app.get(route!(campaign_pages::show, &setup.workspace, &campaign)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .component("campaigns/Show")
        .equals("recipients.0.count", 2)
        .equals("can_manage", false);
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

async fn sending(setup: &Setup, emails: &[&str]) -> laravel::Result<Campaign> {
    for email in emails {
        join(&setup.list, email).await?;
    }
    let mut campaign = draft(setup).await?;
    campaigns::start(&mut campaign, &setup.sender).await?;

    Ok(campaign)
}

async fn recipient(campaign: &Campaign, email: &str) -> laravel::Result<CampaignRecipient> {
    campaign
        .recipients()
        .filter(CampaignRecipient::email.eq(email))
        .first_or_fail()
        .await
}

#[laravel::test]
async fn the_pacer_sends_marketing_mail_and_completes_the_campaign(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;

    pacer::pace().await?;

    let sent = app.resolve::<FakeAws>().await.sent();
    assert_eq!(sent.len(), 2);
    let email = &sent[0];
    assert_eq!(email.configuration_set, format!("sesame-{}-mktg", setup.workspace.slug));
    assert_eq!(email.subject, "Spring is here");
    let unsubscribe = &email.headers[0];
    assert_eq!(unsubscribe.0, "List-Unsubscribe");
    assert!(unsubscribe.1.starts_with('<') && unsubscribe.1.contains("/u/"));
    assert_eq!(email.headers[1].1, "List-Unsubscribe=One-Click");
    let html = email
        .html
        .as_deref()
        .unwrap_or_default()
        .replace("&#x2f;", "/")
        .replace("&amp;", "&");
    assert!(html.contains(&unsubscribe.1[1..unsubscribe.1.len() - 1]));
    let recipient = recipient(&campaign, &email.to[0]).await?;
    assert!(
        email
            .tags
            .contains(&("sesame_recipient".into(), recipient.id.to_string()))
    );
    assert!(
        email
            .tags
            .contains(&("sesame_campaign".into(), campaign.id.to_string()))
    );
    assert_eq!(recipient.status, RecipientStatus::Sent);
    assert!(recipient.ses_message_id.is_some());

    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.status, campaign.sent), (CampaignStatus::Completed, 2));
    assert!(campaign.completed_at.is_some());

    Ok(())
}

#[laravel::test]
async fn the_pacer_keeps_to_the_campaign_rate(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let mut campaign = sending(&setup, &["gil@example.com"]).await?;
    update!(campaign { rate: 1.0 }).await?;
    app.freeze_time();

    pacer::pace().await?;
    assert_eq!(app.resolve::<FakeAws>().await.sent().len(), 1);
    pacer::pace().await?;
    assert_eq!(app.resolve::<FakeAws>().await.sent().len(), 1);

    app.travel(2.seconds());
    pacer::pace().await?;
    assert_eq!(app.resolve::<FakeAws>().await.sent().len(), 2);

    Ok(())
}

#[laravel::test]
async fn throttled_sends_retry_three_times_then_fail(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &["gil+throttle@example.com"]).await?;

    pacer::pace().await?;
    for (attempts, wait) in [(1, 1.minutes()), (2, 5.minutes()), (3, 15.minutes())] {
        let throttled = recipient(&campaign, "gil+throttle@example.com").await?;
        assert_eq!(
            (throttled.status, throttled.attempts),
            (RecipientStatus::Queued, attempts)
        );
        pacer::pace().await?;
        assert_eq!(
            recipient(&campaign, "gil+throttle@example.com").await?.attempts,
            attempts
        );
        app.travel(wait);
        pacer::pace().await?;
    }

    let gil = recipient(&campaign, "gil+throttle@example.com").await?;
    assert_eq!(
        (gil.status, gil.last_error.as_deref()),
        (RecipientStatus::Failed, Some("throttled"))
    );
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(
        (campaign.status, campaign.sent, campaign.failed),
        (CampaignStatus::Completed, 2, 1)
    );

    Ok(())
}

#[laravel::test]
async fn rejected_and_ambiguous_sends_are_never_retried(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &["gil+reject@example.com", "hal+timeout@example.com"]).await?;

    pacer::pace().await?;
    app.travel(1.hours());
    pacer::pace().await?;

    assert_eq!(
        recipient(&campaign, "gil+reject@example.com").await?.status,
        RecipientStatus::Failed
    );
    assert_eq!(
        recipient(&campaign, "hal+timeout@example.com").await?.status,
        RecipientStatus::Uncertain
    );
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 4);
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(
        (campaign.status, campaign.sent, campaign.failed, campaign.uncertain),
        (CampaignStatus::Completed, 2, 1, 1)
    );

    Ok(())
}

#[laravel::test]
async fn people_who_leave_after_launch_are_skipped(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    let ana = setup
        .workspace
        .contacts()
        .filter(Contact::email.eq("ana@example.com"))
        .first_or_fail()
        .await?;
    audience::unsubscribe(&setup.list, &ana, Consent::new(ConsentKind::Unsubscribed, true)).await?;

    pacer::pace().await?;

    let sent = app.resolve::<FakeAws>().await.sent();
    assert_eq!(
        sent.iter().map(|email| email.to[0].as_str()).collect::<Vec<_>>(),
        ["fay@example.com"]
    );
    assert_eq!(
        recipient(&campaign, "ana@example.com").await?.status,
        RecipientStatus::Skipped
    );
    assert_eq!(
        Campaign::find_or_fail(campaign.id).await?.status,
        CampaignStatus::Completed
    );

    Ok(())
}

#[laravel::test]
async fn a_paused_workspace_pauses_its_campaigns(app: Application) -> laravel::Result<()> {
    let mut setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    update!(setup.workspace {
        sending_status: SendingStatus::Paused
    })
    .await?;

    pacer::pace().await?;

    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 0);
    assert_eq!(
        Campaign::find_or_fail(campaign.id).await?.status,
        CampaignStatus::Paused
    );

    Ok(())
}

fn billed_app() -> Application {
    app::testing::configure()
        .with_envs([("BILLING", "creem"), ("CREEM_PRODUCTS", "send_monthly=prod_send")])
        .create()
}

#[laravel::test(app = billed_app)]
async fn losing_marketing_pauses_running_campaigns(app: Application) -> laravel::Result<()> {
    let mut setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    update!(setup.workspace {
        trial_ends_at: Some(laravel::now().timestamp() - 1.hours())
    })
    .await?;
    create!(BillingSubscription {
        workspace_id: setup.workspace.id,
        plan: Plan::Send,
        interval: Interval::Monthly,
        status: SubscriptionStatus::Active,
        product_id: "prod_send",
    })
    .await?;

    pacer::pace().await?;

    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 0);
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(campaign.status, CampaignStatus::Paused);
    assert!(campaign.pause_reason.unwrap().starts_with("Paused: plan changed"));

    Ok(())
}

#[laravel::test]
async fn a_send_that_never_settled_becomes_uncertain(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    let mut stuck = recipient(&campaign, "ana@example.com").await?;
    update!(stuck {
        status: RecipientStatus::Sending
    })
    .await?;

    app.travel(1.hours());
    pacer::pace().await?;

    assert_eq!(
        recipient(&campaign, "ana@example.com").await?.status,
        RecipientStatus::Uncertain
    );
    assert_eq!(app.resolve::<FakeAws>().await.sent().len(), 1);

    Ok(())
}

#[laravel::test]
async fn campaign_managers_pause_resume_and_cancel_campaigns(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let developer = User::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &developer)
        .for_(Membership::workspace, &setup.workspace)
        .create()
        .await?;
    let campaign = sending(&setup, &[]).await?;

    app.post(route!(pause::store, &setup.workspace, &campaign)?)
        .acting_as(&developer)
        .await
        .assert_forbidden();
    app.post(route!(pause::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    let paused = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(
        (paused.status, paused.paused_by),
        (CampaignStatus::Paused, Some(setup.owner.id))
    );
    app.get(route!(dashboard::show, &setup.workspace)?)
        .acting_as(&developer)
        .await
        .assert_inertia()
        .equals("sending.0.status", "paused")
        .equals("sending.0.remaining", 2);
    pacer::pace().await?;
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 0);

    app.delete(route!(pause::destroy, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    assert_eq!(
        Campaign::find_or_fail(campaign.id).await?.status,
        CampaignStatus::Sending
    );

    app.post(route!(cancellations::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    let cancelled = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(cancelled.status, CampaignStatus::Cancelled);
    assert_eq!(
        recipient(&campaign, "ana@example.com").await?.status,
        RecipientStatus::Cancelled
    );
    pacer::pace().await?;
    assert_eq!(app.resolve::<FakeAws>().await.calls_to("ses:SendEmail"), 0);
    app.delete(route!(pause::destroy, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .json(json!({}))
        .await
        .assert_invalid(&["campaign"]);

    Ok(())
}

#[laravel::test]
async fn failed_recipients_can_be_retried_or_discarded(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &["gil+reject@example.com"]).await?;
    pacer::pace().await?;
    assert_eq!(
        Campaign::find_or_fail(campaign.id).await?.status,
        CampaignStatus::Completed
    );
    app.get(route!(campaign_pages::show, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_inertia()
        .has_count("failures", 1)
        .equals("failures.0.email", "gil+reject@example.com");

    app.post(route!(retries::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    let retried = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((retried.status, retried.failed), (CampaignStatus::Sending, 0));
    assert_eq!(
        recipient(&campaign, "gil+reject@example.com").await?.status,
        RecipientStatus::Queued
    );
    pacer::pace().await?;
    assert_eq!(Campaign::find_or_fail(campaign.id).await?.failed, 1);

    app.post(route!(discards::store, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();
    let discarded = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!(
        (discarded.status, discarded.sent, discarded.failed),
        (CampaignStatus::Completed, 2, 0)
    );
    assert_eq!(
        recipient(&campaign, "gil+reject@example.com").await?.status,
        RecipientStatus::Skipped
    );

    Ok(())
}

#[laravel::test]
async fn the_pace_can_be_changed_while_sending(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    let update = route!(campaign_pages::update, &setup.workspace, &campaign)?;

    app.put(&update)
        .acting_as(&setup.owner)
        .json(json!({ "rate": 0 }))
        .await
        .assert_invalid(&["rate"]);
    app.put(&update)
        .acting_as(&setup.owner)
        .json(json!({ "rate": 2.5 }))
        .await
        .assert_redirect();
    assert_eq!(Campaign::find_or_fail(campaign.id).await?.rate, 2.5);
    app.get(route!(campaign_pages::show, &setup.workspace, &campaign)?)
        .acting_as(&setup.owner)
        .await
        .assert_inertia()
        .equals("send_rate", 14.0 * 0.9);

    Ok(())
}

#[laravel::test]
async fn an_event_from_ses_settles_an_uncertain_send(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let campaign = sending(&setup, &[]).await?;
    pacer::pace().await?;
    let mut ana = recipient(&campaign, "ana@example.com").await?;
    update!(ana {
        status: RecipientStatus::Uncertain
    })
    .await?;
    pacer::finish_if_done(campaign.id).await?;
    assert_eq!(Campaign::find_or_fail(campaign.id).await?.uncertain, 1);

    app.tick("ses.ingest").await?;

    let ana = recipient(&campaign, "ana@example.com").await?;
    assert_eq!(ana.status, RecipientStatus::Sent);
    let campaign = Campaign::find_or_fail(campaign.id).await?;
    assert_eq!((campaign.sent, campaign.uncertain), (2, 0));

    Ok(())
}

#[laravel::test]
async fn deleting_a_sender_pauses_the_campaigns_waiting_on_it(app: Application) -> laravel::Result<()> {
    app::testing::fast_control_plane().await?;
    let setup = setup().await?;
    let mut campaign = draft(&setup).await?;
    update!(campaign {
        status: CampaignStatus::Scheduled
    })
    .await?;

    app.get(route!(identities::show, &setup.workspace, &setup.sender)?)
        .acting_as(&setup.owner)
        .await
        .assert_inertia()
        .has_count("selected.campaigns", 1)
        .first("selected.campaigns", |campaign| {
            campaign.equals("name", "Spring sale").etc()
        });

    app.delete(route!(identities::destroy, &setup.workspace, &setup.sender)?)
        .acting_as(&setup.owner)
        .await
        .assert_redirect();

    assert_eq!(
        Campaign::find_or_fail(campaign.id).await?.status,
        CampaignStatus::Paused
    );

    Ok(())
}

#[laravel::test]
async fn campaign_managers_launch_a_campaign_as_they_save_it(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let developer = User::factory().create().await?;
    Membership::factory()
        .role(Role::Developer)
        .for_(Membership::user, &developer)
        .for_(Membership::workspace, &setup.workspace)
        .create()
        .await?;
    let mut sheet = wizard(&setup);
    sheet["launch"] = json!(true);

    app.post(route!(campaign_pages::store, &setup.workspace)?)
        .acting_as(&developer)
        .json(sheet.clone())
        .await
        .assert_forbidden();
    app.post(route!(campaign_pages::store, &setup.workspace)?)
        .acting_as(&setup.owner)
        .json(sheet)
        .await
        .assert_redirect();

    let campaign = setup.workspace.campaigns().first_or_fail().await?;
    assert_eq!((campaign.status, campaign.total), (CampaignStatus::Sending, 2));

    Ok(())
}

#[laravel::test]
async fn replies_to_a_campaign_come_back_to_the_chosen_inbox(app: Application) -> laravel::Result<()> {
    let setup = setup().await?;
    let inbox = create!(Inbox {
        workspace_id: setup.workspace.id,
        identity_id: setup.sender.id,
        name: "Hello",
        local_part: "hello",
        forwarded: false,
    })
    .await?;
    let (_, other) = member(Role::Owner).await?;
    let theirs = create!(Inbox {
        workspace_id: other.id,
        identity_id: verified_domain(&other, "other.io").await?.id,
        name: "Theirs",
        local_part: "hello",
        forwarded: false,
    })
    .await?;
    let store = route!(campaign_pages::store, &setup.workspace)?;
    let mut form = wizard(&setup);

    form["reply_inbox_id"] = json!(theirs.id);
    app.post(&store)
        .acting_as(&setup.owner)
        .json(form.clone())
        .await
        .assert_invalid(&["reply_inbox_id"]);
    form["reply_inbox_id"] = json!(inbox.id);
    app.post(&store)
        .acting_as(&setup.owner)
        .json(form)
        .await
        .assert_redirect();

    let mut campaign = setup.workspace.campaigns().first_or_fail().await?;
    assert_eq!(campaign.reply_inbox_id, Some(inbox.id));
    app.get(route!(campaign_pages::index, &setup.workspace)?)
        .acting_as(&setup.owner)
        .await
        .assert_inertia()
        .has_count("inboxes", 1)
        .equals("reply_inbox_id", inbox.id.to_string());

    campaigns::start(&mut campaign, &setup.sender).await?;
    pacer::pace().await?;
    let sent = app.resolve::<FakeAws>().await.sent();
    assert_eq!(sent[0].reply_to, vec![format!("hello+k{}@in.acme.io", campaign.id)]);

    Ok(())
}
