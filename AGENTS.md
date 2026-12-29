# Laravel for Go Application

This is a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions: `web.go` holds the guest, account and admin routes and calls one function per workspace area (`settings.go`, `sending.go`, `templates.go`, `mailboxes.go`, `marketing.go`); `api.go` and `bare.go` hold the rest.
- `handlers/` — One handler package per area of the app (`campaigns`, `identities`, `templates`, `accounts`, `public`, `subscriptions`…). The area's main resource is plain functions (`campaigns.Index`), and each sub-resource is a type with CRUD methods in its own file (`campaigns/launches.go` → `campaigns.Launches{}.Store`). Only `admin/`, `api/` and `oauth/` hold packages of their own.
- `models/` — Database models (including `CurrentUser`, typed `PolicyKey` constants for `models.Policy`, and query/report helpers).
- `actions/` — Multi-step domain operations shared by handlers, jobs and commands.
- Domain and integration packages live at the root, one per concern: `access` (middleware and guards), `audience` (contacts, lists, consent, and unsubscribe/preference links), `automations`, `aws` (the AWS driver with `fake`, `real`, `iam`, `limiter`), `billing`, `campaigns` (scheduled campaign feeder, warm-up caps, and campaign health), `dmarc`, `dns`, `email` (MIME parsing and HTML-to-plain-text), `feeds`, `links`, `mailbox`, `mailgun`, `mcp`, `onboarding` (CloudFormation quick-create AWS account onboarding), `outbound`, `segments`, `ses` (`ingest` for delivery events, `inbound` for received mail, `sending` for quotas and guardrails), `tracking`, `webhooks`, `website` (checking a sender's website before a production access request), `workflows`.
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs (`jobs.All` registered in `bootstrap.Options()`). Every job and workflow names itself (`JobName`, `WorkflowName`), so moving its package never strands queued work.
- `events/` & `listeners/` — Application events and listeners (`listeners.All` registered in `bootstrap.Options()`).
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.
- `deploy/compose.yml`, `Dockerfile` and `.github/workflows/release.yml` — Self-hosting, which is Docker Compose only (Laravel Cloud runs the hosted SaaS): the Compose file, the image and the tagged release. `docs/self-hosting.md` is the guide, and `commands/start.go` (the image's command) and `doctor.go` are the self-hosting commands.

## Commands

- Run the app locally: `laravel dev` (runs `npm run dev`: starts Postgres, then the app on 8080, the queue worker, Vite, Reverb on 8081 and the scheduler; the Go processes restart on code changes)
- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, add a sub-resource type in its own file in the area's package (`type Pause struct{}` in `handlers/campaigns/pause.go`, with `Store` and `Destroy`) rather than adding custom verb functions to an existing resource, and register it in the area's route file. This app departs from the skill's one-package-per-sub-resource advice on purpose, to keep `handlers/` short.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
- `upgrading-laravel-go` — Upgrading `go.laravel.com` to the latest release and applying applicable changes from the bundled `docs/upgrade.md`.
