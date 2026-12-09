package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
	"app/internal/audience"
	"app/internal/billing"
	"app/internal/guardrails"
	"app/internal/ingest"
	"app/internal/quotas"
	"app/internal/webhooks"
	"app/jobs"
	"app/models"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("sends.requeue_orphans", jobs.RequeueOrphans).EveryMinute().OnOneRunner()
	s.Call("sends.give_up_stale_claims", jobs.GiveUpStaleClaims).EveryMinute().OnOneRunner()
	s.Call("sends.prune_expired_payloads", jobs.PruneExpiredPayloads).Hourly().OnOneRunner()
	s.Call("campaigns.pace", audience.Pace).EverySecond().OnOneRunner()
	s.Call("campaigns.launch_due", actions.LaunchDueCampaigns).EveryFifteenSeconds().OnOneRunner()
	s.Call("guardrails.pause_unhealthy", guardrails.PauseUnhealthy).EveryFifteenMinutes().OnOneRunner()
	s.Call("regions.refresh_quotas", quotas.Refresh).EveryFiveMinutes().OnOneRunner()
	s.Call("events.prune", ingest.Prune).Daily().OnOneRunner()
	s.Call("webhooks.prune", webhooks.Prune).Daily().OnOneRunner()
	s.Call("mcp_calls.prune", models.PruneMcpCalls).Daily().OnOneRunner()
	s.Call("billing.remind_trials", billing.RemindTrials).Hourly().OnOneRunner()
}
