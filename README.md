# Sesame Mail

**All your email, on your own Amazon SES account.**

Sesame Mail is an open-source email platform for transactional email, shared team inboxes, and marketing campaigns. Everything sends and receives through your own AWS account, so you pay Amazon SES rates directly instead of per-email markups.

> **Prefer not to manage a server?** Use the hosted version at **[sesamemail.app](https://sesamemail.app)**. It includes a 7-day free trial and still sends through your own Amazon SES account.

---

## What it does

- **Transactional email** — Send email from your apps with a simple REST API (`POST /v1/send`), scoped API keys, interactive OpenAPI docs (`/docs/api`), delivery/bounce/complaint tracking, automatic suppression lists, and sending guardrails.
- **Shared team inboxes** — Receive inbound email on your own domains, manage threaded conversations with your team, leave internal notes, use saved replies, handle attachments, and forward mail.
- **Marketing campaigns & audiences** — Manage contact lists with CSV imports, double opt-in, hosted unsubscribe and preference pages, scheduled campaigns, warm-up caps, and campaign health checks.
- **Templates & AI (MCP)** — Build versioned Jinja HTML and plain-text templates with live previews. Includes an OAuth-protected [Model Context Protocol](https://modelcontextprotocol.io) endpoint (`/mcp`) so AI assistants can draft, lint, and preview templates.
- **Guided AWS SES setup** — Connect your AWS account with a single CloudShell command, check DNS records, manage multiple SES regions, and let Sesame wire up SNS delivery events and S3 inbound mail for you.
- **Built for self-hosting** — One Docker Compose file to copy and paste, works behind any reverse proxy, no billing or public sign-up page in self-hosted mode, team invitations from Settings, and a built-in `sesame doctor` command to check your setup.

---

## Self-hosting with Docker

You need:

- **An AWS account** for Amazon SES.
- **A Linux server with [Docker](https://docs.docker.com/engine/install/)** (1 GB of RAM is enough).
- **A domain name**, such as `mail.yourdomain.com` or `yourdomain.com` itself, served over HTTPS by a reverse proxy: Coolify, Dokploy, nginx, a hosting panel, or Caddy. AWS only sends delivery events to an `https` address.

### Quick start

On your server, create a `compose.yml` file with this content, and set `APP_URL` to your domain:

```yaml
# Sesame Mail, self-hosted: the app and PostgreSQL. See docs/self-hosting.md.
#
# Sesame answers on port 8000, behind a reverse proxy for HTTPS (Coolify, Dokploy, nginx, Caddy).
# Set APP_URL to your https address, then run: docker compose up -d
services:
    sesame:
        image: ghcr.io/lcodes-dev/sesamemail:latest # Or pin a version, such as :1.0.0
        restart: unless-stopped
        environment:
            # Your domain. It must be https, or AWS sends no delivery events.
            APP_URL: https://mail.yourdomain.com
            # PostgreSQL listens only on a socket the two containers share: no password to set.
            DATABASE_URL: postgres://sesame@/sesame?host=/run/postgresql
            # Only your proxy can reach Sesame, so the headers it passes on are trusted.
            TRUSTED_PROXIES: '*'
            # AWS keys come from SESAME_AWS_* below, not from EC2 instance metadata.
            AWS_EC2_METADATA_DISABLED: 'true'
            # Optional settings, explained in the self-hosting guide:
            # AWS_REGION: eu-west-1
            # SESAME_AWS_ACCESS_KEY_ID: AKIA...
            # SESAME_AWS_SECRET_ACCESS_KEY: ...
            # MAIL_FROM_ADDRESS: sesame@yourdomain.com
        ports:
            # For a proxy on this server. On Coolify or Dokploy, remove these two lines.
            - '127.0.0.1:8000:8000'
        volumes:
            - storage:/app/storage
            - postgres-socket:/run/postgresql
        depends_on:
            postgres:
                condition: service_healthy

    postgres:
        image: postgres:18
        restart: unless-stopped
        command: ['postgres', '-c', 'listen_addresses=']
        environment:
            POSTGRES_USER: sesame
            POSTGRES_DB: sesame
            # With no network port, only containers that share the socket can connect.
            POSTGRES_HOST_AUTH_METHOD: trust
        volumes:
            - postgres:/var/lib/postgresql
            - postgres-socket:/var/run/postgresql
        healthcheck:
            test: ['CMD', 'pg_isready', '-U', 'sesame']
            interval: 5s
            retries: 10

volumes:
    storage: {}
    postgres: {}
    postgres-socket: {}
```

Then start it, and point your proxy at `http://127.0.0.1:8000`:

```sh
docker compose up -d
```

This starts two containers:

- **`sesame`** — generates its encryption key on first run, migrates the database, and runs the web app, queue worker, and scheduler in a single process.
- **`postgres`** — PostgreSQL 18, connected to Sesame over a shared Unix socket (no exposed port or password to manage).

Next, open `https://mail.yourdomain.com` in your browser to create your owner account, connect AWS, and verify your first sending domain.

No reverse proxy yet, or deploying with Coolify? The [self-hosting guide](docs/self-hosting.md#2-start-sesame) shows the Caddy service to add for automatic HTTPS, and the Coolify setup.

### Useful commands

```sh
# Check your installation, AWS connection, sandbox status, and webhooks
docker compose exec sesame sesame doctor

# Update to the latest release
docker compose pull && docker compose up -d

# View application logs
docker compose logs -f sesame
```

For the full walkthrough—including preparing AWS, cost estimates, optional settings, reverse proxies and Caddy, backups, and troubleshooting—see **[docs/self-hosting.md](docs/self-hosting.md)**.

### Running outside Docker

In the self-hosted Docker image, `sesame start` runs migrations, the web server, a queue worker, and the scheduler in one process. If you deploy Sesame elsewhere (such as on Laravel Cloud), run them as separate processes:

| Process | Command |
| --- | --- |
| Web | `laravel serve` |
| Queue worker | `laravel queue:work --concurrency=8` |
| Scheduler | `laravel schedule:work` (or run `schedule:run` every minute via cron) |

---

## Local development

### Prerequisites

- **Go 1.27+**
- **Node.js 22.18+ or 24+**
- **Docker** (used to run the local PostgreSQL 18 container)
- Optional: the `laravel` CLI (anywhere you see `go run . <command>`, you can also run `laravel <command>`)

### Setup

1. Clone the repository and copy the example environment file:

   ```sh
   git clone https://github.com/lcodes-dev/sesamemail.app.git
   cd sesamemail.app
   cp .env.example .env
   ```

   By default, `.env.example` sets `AWS_DRIVER=fake`, so you can develop and test locally without an AWS account. An application key is generated automatically in `storage/app.key` on first start.

2. Install frontend dependencies:

   ```sh
   npm install
   ```

3. Start the local PostgreSQL container and run migrations:

   ```sh
   docker compose up -d --wait
   go run . migrate
   ```

4. Start the development servers:

   ```sh
   npm run dev
   ```

   This starts PostgreSQL (if not already running), the Go web server at `http://localhost:8080`, the queue worker, Vite, Reverb on port `8081`, and the scheduler. Go processes rebuild automatically when files change.

5. Open `http://localhost:8080` to create your local owner account on the setup page.

### Common commands

| Task | Command |
| --- | --- |
| Run Go tests | `go test ./...` |
| Vet Go code | `go vet ./...` |
| Format Go code | `gofmt -w .` |
| Typecheck TypeScript | `npm run types:check` |
| Lint and format frontend | `npm run check` / `npm run check:fix` |
| Build frontend assets | `npm run build` |
| Build a local binary (`storage/framework/local/sesame`) | `npm run build:local` |

---

## Tech stack

- **Backend:** Go with [Laravel for Go](https://laravel.com/go/docs) (`v0.4`), PostgreSQL 18
- **Frontend:** Inertia v3, React 19, TypeScript, Tailwind CSS v4, Vite Plus
- **Email infrastructure:** Amazon SES, SNS, and S3

---

## Documentation

- [Self-hosting guide](docs/self-hosting.md) — AWS setup, Docker configuration, backups, and troubleshooting
- [Releasing](docs/releasing.md) — Tagging releases, Docker images, and deployment flow
- API documentation — Available in any running instance at `/docs/api` (OpenAPI spec at `/v1/openapi.json`)

---

## Contributing

Contributions are welcome! Whether it's a bug report, a documentation fix, or a pull request:

1. Open an issue to discuss larger changes before starting work.
2. Fork the repository and create a branch from `main`.
3. Run the checks before opening a pull request:
   ```sh
   gofmt -w .
   go vet ./...
   go test ./...
   npm run types:check
   npm run check
   ```
4. Open a pull request describing what changed and why.

---

## Security

If you discover a security vulnerability, please do not open a public issue. Instead, report it privately using [GitHub Security Advisories](https://github.com/lcodes-dev/sesamemail.app/security/advisories/new) so it can be addressed before public disclosure.

## License

Sesame Mail is open-source software licensed under the [MIT License](LICENSE.md).
