mod aws_publish_template;
mod run;
mod user_reset_link;

use laravel::schedule::{self, Schedule};

use crate::actions::{campaigns, pacer};
use crate::models::McpCall;
use crate::{billing, guardrails, ingest, jobs, quotas, webhooks};

#[schedule::tasks]
fn schedule(schedule: &mut Schedule) {
    schedule
        .call(jobs::requeue_orphans)
        .name("sends.requeue_orphans")
        .every_minute()
        .on_one_runner();
    schedule
        .call(jobs::give_up_stale_claims)
        .name("sends.give_up_stale_claims")
        .every_minute()
        .on_one_runner();
    schedule
        .call(pacer::pace)
        .name("campaigns.pace")
        .every_second()
        .on_one_runner();
    schedule
        .call(campaigns::launch_due)
        .name("campaigns.launch_due")
        .every_fifteen_seconds()
        .on_one_runner();
    schedule
        .call(guardrails::pause_unhealthy)
        .name("guardrails.pause_unhealthy")
        .every_fifteen_minutes()
        .on_one_runner();
    schedule
        .call(quotas::refresh)
        .name("regions.refresh_quotas")
        .every_five_minutes()
        .on_one_runner();
    schedule
        .call(ingest::prune)
        .name("events.prune")
        .daily()
        .on_one_runner();
    schedule
        .call(webhooks::prune)
        .name("webhooks.prune")
        .daily()
        .on_one_runner();
    schedule
        .call(McpCall::prune)
        .name("mcp_calls.prune")
        .daily()
        .on_one_runner();
    schedule
        .call(billing::remind_trials)
        .name("billing.remind_trials")
        .hourly()
        .on_one_runner();
    schedule
        .call(jobs::prune_expired_payloads)
        .name("sends.prune_expired_payloads")
        .hourly()
        .on_one_runner();
}
