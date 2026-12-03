use app::jobs::{SendMessage, give_up_stale_claims, requeue_orphans};
use app::models::{
    ApiKey, AttemptOutcome, IdentityKind, IdentityStatus, Message, MessageState, Role, Scope, SendingStatus,
    TransientPayload, Workspace,
};
use app::services::aws::FakeAws;
use app::testing::{identity, member, sending_region};
use laravel::model::update;
use laravel::queue;
use laravel::testing::prelude::*;
use laravel::time::SignedDuration;
use serde_json::json;

async fn admitted(app: &Application, to: &str) -> laravel::Result<(Workspace, Message)> {
    let (user, workspace) = member(Role::Owner).await?;
    let region = sending_region(&workspace, "eu-west-1").await?;
    let mut domain = identity(&region, IdentityKind::Domain, "acme.io").await?;
    update!(domain {
        status: IdentityStatus::Verified
    })
    .await?;
    let (_, key) = ApiKey::issue(&workspace, "App", Scope::Send, &user).await?;

    app.post("/v1/send")
        .token(&key)
        .json(json!({ "from": "hello@acme.io", "to": [to], "subject": "Hi", "text": "Hello" }))
        .await
        .assert_status(202);
    let message = workspace.messages().first_or_fail().await?;

    Ok((workspace, message))
}

async fn ses_calls(app: &Application) -> usize {
    app.resolve::<FakeAws>().await.calls_to("ses:SendEmail")
}

#[laravel::test]
async fn admission_queues_the_send(app: Application) -> laravel::Result<()> {
    let queue = queue::fake();
    let (_, message) = admitted(&app, "a@example.com").await?;

    queue.assert_pushed_where::<SendMessage>(|job| job.message_id == message.id);

    Ok(())
}

#[laravel::test]
async fn an_accepted_send_keeps_the_ses_id_and_drops_the_content(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, message) = admitted(&app, "a@example.com").await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Accepted);
    assert!(message.ses_message_id.is_some());
    assert!(TransientPayload::find(message.id).await?.is_none());
    let attempt = message.send_attempts().first_or_fail().await?;
    assert_eq!(attempt.outcome, Some(AttemptOutcome::Accepted));
    assert_eq!(ses_calls(&app).await, 1);

    Ok(())
}

#[laravel::test]
async fn a_definite_rejection_is_final(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, message) = admitted(&app, "a+reject@example.com").await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Rejected);
    assert_eq!(message.state_reason.as_deref(), Some("ses_rejected:MessageRejected"));
    assert!(TransientPayload::find(message.id).await?.is_none());

    Ok(())
}

#[laravel::test]
async fn ambiguous_transport_outcomes_are_uncertain_and_never_resent(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();

    for (index, to) in ["a+timeout@example.com", "a+error@example.com", "a+noid@example.com"]
        .iter()
        .enumerate()
    {
        let (_, message) = admitted(&app, to).await?;

        app.job(SendMessage { message_id: message.id }).await.assert_succeeded();
        app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

        let message = Message::find_or_fail(message.id).await?;
        assert_eq!(message.state, MessageState::Uncertain);
        assert_eq!(message.state_reason.as_deref(), Some("transport_ambiguous"));
        assert_eq!(ses_calls(&app).await, index + 1);
    }

    Ok(())
}

#[laravel::test]
async fn throttling_releases_the_send_until_the_retries_run_out(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, mut message) = admitted(&app, "a+throttle@example.com").await?;

    app.job(SendMessage { message_id: message.id }).await.assert_released();
    let mut throttled = Message::find_or_fail(message.id).await?;
    assert_eq!(throttled.state, MessageState::Queued);
    assert_eq!(throttled.throttle_count, 1);

    update!(throttled { throttle_count: 5 }).await?;
    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();
    message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Rejected);
    assert_eq!(message.state_reason.as_deref(), Some("throttled"));

    Ok(())
}

#[laravel::test]
async fn a_send_found_mid_flight_is_uncertain_without_calling_ses(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, mut message) = admitted(&app, "a@example.com").await?;
    update!(message {
        state: MessageState::Sending,
        claimed_at: Some(laravel::now())
    })
    .await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Uncertain);
    assert_eq!(message.state_reason.as_deref(), Some("recovered_sending_attempt"));
    assert_eq!(ses_calls(&app).await, 0);

    Ok(())
}

#[laravel::test]
async fn expired_content_is_rejected_without_calling_ses(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, message) = admitted(&app, "a@example.com").await?;
    TransientPayload::query()
        .filter(TransientPayload::message_id.eq(message.id))
        .delete()
        .await?;

    app.job(SendMessage { message_id: message.id }).await.assert_succeeded();

    assert_eq!(
        Message::find_or_fail(message.id).await?.state_reason.as_deref(),
        Some("payload_expired")
    );
    assert_eq!(ses_calls(&app).await, 0);

    Ok(())
}

#[laravel::test]
async fn paused_workspaces_hold_their_sends(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (mut workspace, message) = admitted(&app, "a@example.com").await?;
    update!(workspace {
        sending_status: SendingStatus::Paused
    })
    .await?;

    app.job(SendMessage { message_id: message.id }).await.assert_released();

    assert_eq!(Message::find_or_fail(message.id).await?.state, MessageState::Queued);
    assert_eq!(ses_calls(&app).await, 0);

    Ok(())
}

#[laravel::test]
async fn orphaned_sends_are_dispatched_again(app: Application) -> laravel::Result<()> {
    let queue = queue::fake();
    admitted(&app, "a@example.com").await?;

    app.travel(SignedDuration::from_mins(11));
    requeue_orphans().await?;

    queue.assert_pushed_times::<SendMessage>(2);

    Ok(())
}

#[laravel::test]
async fn stale_claims_become_uncertain(app: Application) -> laravel::Result<()> {
    let _queue = queue::fake();
    let (_, mut message) = admitted(&app, "a@example.com").await?;
    update!(message {
        state: MessageState::Sending,
        claimed_at: Some(laravel::now())
    })
    .await?;

    app.travel(SignedDuration::from_mins(6));
    give_up_stale_claims().await?;

    let message = Message::find_or_fail(message.id).await?;
    assert_eq!(message.state, MessageState::Uncertain);
    assert_eq!(message.state_reason.as_deref(), Some("recovered_stale_claim"));

    Ok(())
}
