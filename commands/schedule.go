package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/actions"
	"app/audience"
	"app/billing"
	"app/guardrails"
	"app/ingest"
	"app/jobs"
	"app/models"
	"app/webhooks"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("sends.requeue_orphans", jobs.RequeueOrphans).EveryMinute().OnOneRunner()
	s.Call("sends.give_up_stale_claims", jobs.GiveUpStaleClaims).EveryMinute().OnOneRunner()
	s.Call("sends.prune_expired_payloads", jobs.PruneExpiredPayloads).Hourly().OnOneRunner()
	s.Call("campaigns.pace", audience.Pace).EverySecond().OnOneRunner()
	s.Call("campaigns.launch_due", actions.LaunchDueCampaigns).EveryFifteenSeconds().OnOneRunner()
	s.Call("guardrails.pause_unhealthy", guardrails.PauseUnhealthy).EveryFifteenMinutes().OnOneRunner()
	s.Call("tenants.sync_statuses", guardrails.SyncTenantStatuses).EveryFifteenMinutes().OnOneRunner()
	s.Call("billing.report_usage", billing.ReportUsage).EveryFifteenMinutes().OnOneRunner()
	s.Call("events.prune", ingest.Prune).Daily().OnOneRunner()
	s.Call("webhooks.prune", webhooks.Prune).Daily().OnOneRunner()
	s.Call("mcp_calls.prune", models.PruneMcpCalls).Daily().OnOneRunner()
}
