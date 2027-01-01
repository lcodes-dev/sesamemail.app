package commands

import (
	"context"
	"time"

	"go.laravel.com/schedule"

	"app/actions"
	"app/automations"
	"app/billing"
	"app/campaigns"
	"app/dmarc"
	"app/jobs"
	"app/mailbox"
	"app/models"
	"app/onboarding"
	"app/postmaster"
	"app/ses/inbound"
	"app/ses/ingest"
	"app/ses/sending"
	"app/tracking"
	"app/webhooks"
)

// Schedule runs low-frequency maintenance and pruning tasks so the app and database can scale to zero when idle.
// Real-time work (SNS webhooks, campaign feeding, scheduled campaign launches, bounce/complaint guardrails) is
// event-driven via webhooks and delayed/self-chaining jobs.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	// Hourly maintenance (all run together at the top of the hour so idle compute sleeps the other ~55 minutes).
	s.Call("sends.requeue_orphans", jobs.RequeueOrphans).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("sends.release_lost_schedules", actions.ReleaseLostSchedules).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("sends.give_up_stale_claims", jobs.GiveUpStaleClaims).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("sends.prune_expired_payloads", jobs.PruneExpiredPayloads).Hourly().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("billing.remind_trials", billing.RemindTrials).Hourly().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("inbound.release_held", inbound.ReleaseHeld).Hourly().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("webhooks.requeue_lost", webhooks.RequeueLost).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("campaigns.launch_due", actions.LaunchDueCampaigns).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("automations.wake_lost", automations.WakeLost).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("feeds.read_due", actions.ReadDueFeeds).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("suppressions.sync", actions.SyncAllSuppressions).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	// A release that changes the template publishes it here, so Update permissions links don't open a missing file.
	s.Call("aws.publish_template", onboarding.PublishTemplate).Hourly().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)

	// Daily housekeeping and safety sweeps.
	s.Call("regions.refresh_quotas", sending.RefreshQuotas).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("campaigns.judge_providers", campaigns.JudgeProviders).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("postmaster.pull", postmaster.PullAll).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("aws.refresh_dedicated_ips", actions.RefreshDedicatedIPs).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("campaigns.advance_recoveries", campaigns.AdvanceRecoveries).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("guardrails.pause_unhealthy", sending.PauseUnhealthy).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("aws.unsubscribe_lapsed", actions.UnsubscribeLapsedWorkspaces).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("aws.keep_subscriptions", actions.KeepSubscriptions).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("inbound.keep_mail", inbound.KeepMail).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("inbound.recover_missed", inbound.RecoverMissed).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("mailbox.classify", mailbox.Refresh).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("events.prune", ingest.Prune).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("suppressions.restore_blocked", ingest.RestoreBlocked).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("tracking.watch", tracking.Watch).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("dmarc.prune", dmarc.Prune).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("webhooks.prune", webhooks.Prune).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("campaigns.forget_relayed", actions.ForgetRelayed).Daily().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("mcp_calls.prune", models.PruneMcpCalls).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("api_keys.prune", models.PruneApiKeyUsage).Daily().OnOneRunner().WithoutOverlapping()
}
