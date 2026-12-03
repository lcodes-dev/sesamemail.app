mod run;
mod user_reset_link;

use laravel::schedule::{self, Schedule};

use crate::{ingest, jobs, webhooks};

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
        .call(jobs::prune_expired_payloads)
        .name("sends.prune_expired_payloads")
        .hourly()
        .on_one_runner();
}
