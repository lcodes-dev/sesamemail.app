# How Sesame uses Laravel for Go

This is the checklist from Phase 4b of the simplification plan, written against `go.laravel.com` v0.7.0 and its docs
in the module cache. Each row is a framework feature, where Sesame uses it, or why it deliberately doesn't. Update a
row when the code it describes changes.

## One way to do each thing

| Task | The one way | Notes |
|---|---|---|
| Send an email | `actions.Admit` (or `(*actions.Admission).Send`) stores a `messages` row, reserves the region's next send slot and dispatches `jobs.SendMessage` with `queue.DelayUntil` | API, MCP, test sends, replies, automations and campaigns (through `campaigns.FeedCampaign`) all call it. Only `jobs.SendMessage` calls the driver's `SendEmail`. |
| Receive AWS notifications | SNS HTTPS webhooks (`webhooks.ses.events`, `webhooks.ses.inbound`, `webhooks.aws.onboarding`) | Event ingest, inbound mail and `onboarding`, backed by daily S3 recovery sweeps (`ses/inbound/recover.go`). |
| Limit a rate | `rate` | HTTP routes use `middleware.Throttle`, `auth.Attempt` limits logins itself, the AWS limiter uses `rate.Attempt`. The send rate itself is the send slot on `connection_regions.next_send_at`, not a limiter. |
| Count usage | `models.CountUsage` (`UpsertSet` with `db.Excluded`) | Ingest drops use `models.CountDrop`, same shape. |
| Gate on billing | `billing.GateOf(...).CanSend()`, `.Has(feature)`, `.Locked()` | |
| Record an audit entry | `models.Audit{...}.Record(ctx)` | |
| Record an AWS call | `workflows.RecordAWSCall` | Workflows wrap it as `recordRegionCall`, which also loads the region's target. |
| Tell a workspace something | `notifications.TellOwners` | Uses `notification.QueueAll`. |

## Models and queries (`models.md`, `queries.md`, `model-relationships.md`)

| Question | Answer |
|---|---|
| Every write through a model or the builder? | Yes, with four exceptions the builder can't express: the insert-selects of campaign recipients (`StartCampaign`, `addPeople` in `actions/relay.go`), the engagement upserts, and Postgres's own advisory locks and `statement_timeout`. Rows that take their values from another table use `UpdateFrom`. |
| Raw reads live next to their models? | Yes. `handlers/` has no `db.Select`; page reports are in `models/overview.go`, `models/campaign_reports.go`, `models/automation_reports.go`, `models/deliverability.go` and `models/reports.go`. Every status in a query is bound from its constant. |
| Foreign keys followed as relationships, loaded with `With`? | Yes where a page shows the related row (memberships with users, conversations with inboxes, campaigns with identities). Reports that only need a name join in SQL instead, because one query beats a relationship load per list. |
| Repeated conditions as scopes? | Workspace ownership is a relationship (`model.Related(workspace, ...)`) everywhere, and active connection regions use `models.ActiveRegions` (`archived_at IS NULL`). |
| Unbounded `Get`? | The long lists are paginated (events, conversations, list members and suppressions); schedule tasks read due rows with a `Limit` and `SkipLocked`. Regions, identities, inboxes, templates and campaigns are a workspace's own setup and stay small. |
| Row locks? | `LockForNoKeyUpdate`, so inserts that refer to the row don't wait. `LockForUpdate` only where the row is deleted next (`inbound.releaseNext`). |
| Multi-write actions in one transaction, with jobs and notifications inside? | Yes. `queue.Dispatch` and `notification.QueueAll` inside `db.Transaction` push after commit. |

## Queues (`queues.md`)

| Question | Answer |
|---|---|
| Jobs carry only ids, declare options, safe to run twice? | Yes. Jobs are registered in `bootstrap/app.go` (`jobs.All` plus domain-package jobs), and each declares its own `JobName` and `JobOptions`. `SendMessage` claims its row before sending, so a second run does nothing. |
| Waiting or retrying in a loop? | No. Throttles `Release` with the time AWS gives; a send slot in the future is `DelayUntil`. |
| Fan-out a bulk or batch? | Campaign fan-out is `campaigns.FeedCampaign`, a self-chaining job that admits recipients as send slots free up, because pushing every recipient's job at once would queue them hours ahead. |
| Each job on the right queue? | Every job runs on the `default` queue so one worker serves everything; per-job timeouts stay under Laravel Cloud's managed-queue limit. |

## Workflows (`workflows.md`)

| Question | Answer |
|---|---|
| I/O inside steps, one side effect per step, stable names? | Yes. Region wiring is one named step per AWS resource (`pipeline.wire`), and receiving has "check region", "create bucket", "allow SES to publish", "activate rule set", "mark receiving", "add receipt rule". Parallel reads use `run.Go`. |
| Permanent errors `Fatal`, throttles `RetryAfter`? | Yes, through `stepError` in `workflows/`. |
| `StartOnce` keys express the real uniqueness? | Yes. `ConnectAws` is keyed by connection, `EnableRegion` and `WireRegion` by region, `VerifyIdentity` by identity, receiving by identity. |
| Workflow or job? | Workflows are the multi-step AWS setups and identity verification, which wait minutes to days. Sends and imports are jobs. Automations are rows (`enrollments`) that one job moves on: people wait for weeks, and an event or an unsubscribe has to find who is waiting. |

## Scheduling and ticks (`scheduling.md`, `tasks.md`)

| Question | Answer |
|---|---|
| Entries thin? | Yes, each calls one function (`commands/schedule.go`). |
| Once across servers: scheduler with `OnOneRunner`; per process: a tick? | Yes. Every scheduled task is `OnOneRunner` with `WithoutOverlapping`. |
| `task.Each` only where one failure should stop the rest? | Inbound recovery (`ses/inbound/recover.go`) and quota refreshes (`ses/sending/quotas.go`) use `task.Each` across regions, logging per-region failures and returning nil so one region never stops another. |

## Mail and notifications (`mail.md`, `notifications.md`)

| Question | Answer |
|---|---|
| Account emails are mailables, operational alerts notifications? | Yes. Verification, password reset and invitation are mailables queued with `mail.To`. Sending paused, campaign paused, connection needs attention, identity verification failed and trial ending are notifications in `notifications/`. |
| Everything queued? | Yes, nothing is sent inside a request. |

## Rate limiting, cache, HTTP client (`rate-limiting.md`, `cache.md`, `http-client.md`)

| Question | Answer |
|---|---|
| Every public POST throttled? | Login, forgot password, reset password, register, email verification, OAuth register and token, and the API are throttled. Not throttled on purpose: signed URLs (`/c`, `/u`, `/password-resets`), the Creem webhook (signed), `/setup` (only reachable before the first user exists), and `/invitations/{token}`, which needs a 40-character `str.Random` token. |
| Hand-written limiters, locks or retry loops? | None left. The AWS limiter is `rate.Attempt`; campaign feeding, newsletter setup, and first-admin setup use `cache.Lock`. |

## Validation and authorization (`validation.md`, `authorization.md`)

| Question | Answer |
|---|---|
| Hand-written input checks? | One: `plausibleEmail` in the contact import checks CSV rows. It stays because `rule.Email` accepts single-label domains such as `a@localhost`, which SES can't deliver to, and an import checks thousands of rows outside a request. |
| Handlers authorize the ability, not just membership? | Yes, each handler checks its policy's ability (`Can`) for the resource it changes. |

## Inertia (`inertia.md`)

| Question | Answer |
|---|---|
| Props that cost a query lazy or deferred? | Dashboard, infinite-scroll pages (`inboxes.Index`, `contactlists.Show`, `events.Index`, `suppressions.Index`), and live-AWS import pages wrap secondary/expensive props in `inertia.Lazy` so partial reloads skip them. |

## Helpers (`strings.md`, `time.md`)

| Question | Answer |
|---|---|
| Hand-written formatting, parsing or date arithmetic? | No. Time comes from `date.Now(ctx)` so tests can travel; random tokens and ids use `str`. |
