# How Sesame uses Laravel for Go

This is the checklist from Phase 4b of the simplification plan, written against `go.laravel.com` v0.2.0 and its docs
in the module cache. Each row is a framework feature, where Sesame uses it, or why it deliberately doesn't. Update a
row when the code it describes changes.

## One way to do each thing

| Task | The one way | Notes |
|---|---|---|
| Send an email | `actions.Send` stores a `messages` row, reserves the region's next send slot and dispatches `jobs.SendMessage` with `queue.DelayUntil` | API, MCP, test sends, replies and campaigns (through `audience.Feed`) all call it. Only `jobs.SendMessage` calls the driver's `SendEmail`. |
| Read an SQS queue | `aws.Drain` | Event ingest, inbound mail and onboarding. |
| Limit a rate | `rate` | HTTP routes use `middleware.Throttle`, login uses `rate.Check`/`rate.Hit` as the auth docs show, the AWS limiter uses `rate.Attempt`. The send rate itself is the send slot on `connection_regions.next_send_at`, not a limiter. |
| Count usage | `models.CountUsage` (`UpsertSet` with `db.Excluded`) | Ingest drops use `models.CountDrop`, same shape. |
| Gate on billing | `billing.GateOf(...).CanSend()`, `.Has(feature)`, `.Locked()` | |
| Record an audit entry | `models.Audit{...}.Record(ctx)` | |
| Record an AWS call | `models.RecordAWSCall` | Workflows wrap it as `recordRegionCall`, which also loads the region's target. |
| Tell a workspace something | `notifications.TellManagers` (owners and admins), `notifications.TellOwners` (billing) | Both use `notification.QueueAll`. |

## Models and queries (`models.md`, `queries.md`, `model-relationships.md`)

| Question | Answer |
|---|---|
| Every write through a model or the builder? | Yes, except `StartCampaign`'s insert-select of recipients, which the builder can't express; it has a comment saying so. |
| Raw reads live next to their models? | Yes. `handlers/` has no `db.Select`; page reports are in `models/overview.go`, `models/campaign_reports.go` and `models/reports.go`. Every status in a query is bound from its constant. |
| Foreign keys followed as relationships, loaded with `With`? | Yes where a page shows the related row (memberships with users, conversations with inboxes, campaigns with identities). Reports that only need a name join in SQL instead, because one query beats a relationship load per list. |
| Repeated conditions as scopes? | Workspace ownership is a relationship (`model.Related(workspace, ...)`) everywhere. There is no `archived_at` column left to scope. |
| Unbounded `Get`? | The long lists are paginated (events, conversations, list members and the API lists); schedule tasks read due rows with a `Limit` and `SkipLocked`. Regions, identities, inboxes, templates and campaigns are a workspace's own setup and stay small. **Open:** the suppressions page loads every suppression, and a workspace with a large bounce history should get pagination there. |
| Multi-write actions in one transaction, with jobs and notifications inside? | Yes. `queue.Dispatch` and `notification.QueueAll` inside `db.Transaction` push after commit. |

## Queues (`queues.md`)

| Question | Answer |
|---|---|
| Jobs carry only ids, declare options, safe to run twice? | Yes. The table in `jobs/jobs.go` lists queue, tries, timeout and failed hook for each of the four jobs. `SendMessage` claims its row before sending, so a second run does nothing. |
| Waiting or retrying in a loop? | No. Throttles `Release` with the time AWS gives; a send slot in the future is `DelayUntil`. |
| Fan-out a bulk or batch? | Campaign fan-out is `audience.Feed`, a scheduled feeder that admits recipients as send slots free up, because a batch would push every recipient's job at once and the slots would push most of them hours ahead. |
| Each job on the right queue? | `sends` for sending, `imports` for imports (long), `default` for the rest. Workers start with `--queue` (see README). |

## Workflows (`workflows.md`)

| Question | Answer |
|---|---|
| I/O inside steps, one side effect per step, stable names? | Yes. Region wiring is one named step per AWS resource (`pipeline.wire`), and receiving has "check region", "create bucket", "allow SES to publish", "activate rule set", "mark receiving", "add receipt rule". Parallel reads use `run.Go`. |
| Permanent errors `Fatal`, throttles `RetryAfter`? | Yes, through `aws.StepError`. |
| `StartOnce` keys express the real uniqueness? | Yes. `ConnectAws` is keyed by connection, `EnableRegion` and `WireRegion` by region, `VerifyIdentity` by identity, receiving by identity. |
| Workflow or job? | Workflows are the multi-step AWS setups and identity verification, which wait minutes to days. Sends, webhooks and imports are jobs. |

## Scheduling and ticks (`scheduling.md`, `tasks.md`)

| Question | Answer |
|---|---|
| Entries thin? | Yes, each calls one function (`commands/schedule.go`). |
| Once across servers: scheduler with `OnOneRunner`; per process: a tick? | Yes. Every scheduled task is `OnOneRunner` with `WithoutOverlapping`. SQS polling is a tick on the default-queue workers, with a `cache.Lock` per region. |
| `task.Each` only where one failure should stop the rest? | Ingest and inbound use `task.Each` across regions, but each region's handler logs and returns nil on its own failure, so one region never stops another (B17). |

## Mail and notifications (`mail.md`, `notifications.md`)

| Question | Answer |
|---|---|
| Account emails are mailables, operational alerts notifications? | Yes. Verification, password reset and invitation are mailables queued with `mail.To`. Sending paused, campaign paused, connection needs attention, identity verification failed and trial ending are notifications in `notifications/`. |
| Everything queued? | Yes, nothing is sent inside a request. |

## Rate limiting, cache, HTTP client (`rate-limiting.md`, `cache.md`, `http-client.md`)

| Question | Answer |
|---|---|
| Every public POST throttled? | Login, forgot password, register, email verification, OAuth register and token, and the API are throttled. Not throttled on purpose: signed URLs (`/c`, `/u`, `/password-resets`), the Creem webhook (signed), `/setup` (only reachable before the first user exists), and `/reset-password` and `/invitations/{token}`, which need a random token (the framework's reset token, a 40-character `str.Random` for invitations). |
| Hand-written limiters, locks or retry loops? | None left. The AWS limiter is `rate.Attempt`; per-region polling uses `cache.Lock`; setup uses `cache.Lock(...).BlockRun`. |

## Validation and authorization (`validation.md`, `authorization.md`)

| Question | Answer |
|---|---|
| Hand-written input checks? | One: `plausibleEmail` in the contact import checks CSV rows. It stays because `rule.Email` accepts single-label domains such as `a@localhost`, which SES can't deliver to, and an import checks thousands of rows outside a request. |
| Handlers authorize the ability, not just membership? | Yes, each handler checks its policy's ability (`Can`) for the resource it changes. |

## Inertia (`inertia.md`)

| Question | Answer |
|---|---|
| Props that cost a query lazy or deferred? | Not yet, deliberately. Every page's props are a handful of indexed queries on one workspace, and partial reloads already skip what a form doesn't need. Deferring would add loading states to the frontend for no measured gain. The first candidates if a page gets slow: the overview's latest events and AI drafts, and the conversation sidebar's "sent to" list. |

## Helpers (`strings.md`, `time.md`)

| Question | Answer |
|---|---|
| Hand-written formatting, parsing or date arithmetic? | No. Time comes from `date.Now(ctx)` so tests can travel; random tokens and ids use `str`. |
