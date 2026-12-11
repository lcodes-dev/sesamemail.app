package commands

import (
	"context"
	"time"

	"go.laravel.com/schedule"

	"app/actions"
	"app/audience"
	"app/billing"
	"app/jobs"
	"app/models"
	"app/ses/ingest"
	"app/ses/sending"
	"app/webhooks"
)

// Schedule runs every task on one runner, and never starts a run while the last one is still going: OnOneRunner
// alone lets a run that outlasts its minute overlap the next.
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("sends.requeue_orphans", jobs.RequeueOrphans).EveryMinute().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("sends.give_up_stale_claims", jobs.GiveUpStaleClaims).EveryMinute().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("sends.prune_expired_payloads", jobs.PruneExpiredPayloads).Hourly().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("campaigns.feed", audience.Feed).EverySecond().OnOneRunner().WithoutOverlappingFor(time.Minute)
	s.Call("campaigns.launch_due", actions.LaunchDueCampaigns).EveryFifteenSeconds().OnOneRunner().WithoutOverlappingFor(10 * time.Minute)
	s.Call("guardrails.pause_unhealthy", sending.PauseUnhealthy).EveryFifteenMinutes().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("regions.refresh_quotas", sending.RefreshQuotas).EveryFiveMinutes().OnOneRunner().WithoutOverlappingFor(time.Hour)
	s.Call("events.prune", ingest.Prune).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("webhooks.prune", webhooks.Prune).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("mcp_calls.prune", models.PruneMcpCalls).Daily().OnOneRunner().WithoutOverlapping()
	s.Call("billing.remind_trials", billing.RemindTrials).Hourly().OnOneRunner().WithoutOverlappingFor(time.Hour)
}
