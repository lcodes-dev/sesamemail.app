use app::models::{ConnectionRegion, RegionStatus, Role};
use app::quotas;
use app::services::aws::{OutgoingEmail, SendOutcome, SesGateway, Target};
use app::testing::{member, sending_region};
use laravel::model::update;
use laravel::testing::prelude::*;

#[laravel::test]
async fn regions_pick_up_what_ses_counted_as_sent(app: Application) -> laravel::Result<()> {
    let (_, workspace) = member(Role::Owner).await?;
    let mut region = sending_region(&workspace, "eu-west-1").await?;
    update!(region {
        status: RegionStatus::Sandbox,
        max_24h: 200.0
    })
    .await?;
    let ses = app.resolve::<dyn SesGateway>().await;
    let target = Target {
        connection: region.aws_connection_id,
        region: "eu-west-1".to_owned(),
    };
    let email = OutgoingEmail {
        from: "hello@acme.io".to_owned(),
        to: vec!["ada@example.com".to_owned(), "grace@example.com".to_owned()],
        subject: "Hi".to_owned(),
        text: Some("Hello".to_owned()),
        configuration_set: "sesame-acme".to_owned(),
        ..OutgoingEmail::default()
    };
    assert!(matches!(
        ses.send_email(&target, &email).await,
        SendOutcome::Accepted { .. }
    ));

    quotas::refresh().await?;

    let region = ConnectionRegion::find_or_fail(region.id).await?;
    assert_eq!(region.sent_24h, 2.0);
    assert_eq!(region.max_24h, 50_000.0);
    assert_eq!(region.status, RegionStatus::Production);
    assert!(region.quota_checked_at.is_some());

    Ok(())
}
