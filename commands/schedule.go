package commands

import (
	"context"

	"go.laravel.com/schedule"

	"app/ingest"
	"app/jobs"
	"app/webhooks"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("sends.requeue_orphans", jobs.RequeueOrphans).EveryMinute().OnOneRunner()
	s.Call("sends.give_up_stale_claims", jobs.GiveUpStaleClaims).EveryMinute().OnOneRunner()
	s.Call("sends.prune_expired_payloads", jobs.PruneExpiredPayloads).Hourly().OnOneRunner()
	s.Call("events.prune", ingest.Prune).Daily().OnOneRunner()
	s.Call("webhooks.prune", webhooks.Prune).Daily().OnOneRunner()
}
