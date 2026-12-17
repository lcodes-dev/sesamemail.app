# Self-hosting Sesame Mail

Sesame Mail is open source, and you can run it on your own server. A self-hosted install is the same app as the hosted one at sesamemail.app, with SaaS mode turned off: there's no public sign-up, no marketing site, no billing and no admin area. You get one platform owner, workspaces that you invite your team into, and every feature (transactional sending and the API, inboxes, marketing campaigns, the MCP server) with nothing locked.

Sesame never sends email itself. Everything goes out through Amazon SES in an AWS account you own, so you pay AWS for sending and nothing else.

> **Draft.** Written from `main` at `fc3d80d` (Dec 17, 2026). Every command, variable, route and AWS permission here was checked against the code and the bundled framework docs. The walk-through has not been run end to end on a fresh server yet; the items marked ⚠️ are the uncertain ones (listed again at the end).

---

## Contents

1. [What you need](#1-what-you-need)
2. [How it fits together](#2-how-it-fits-together)
3. [Build the app](#3-build-the-app)
4. [Configure the environment](#4-configure-the-environment)
5. [Database and first run](#5-database-and-first-run)
6. [Run the server, worker and scheduler](#6-run-the-server-worker-and-scheduler)
7. [Put HTTPS in front](#7-put-https-in-front)
8. [Create the owner account](#8-create-the-owner-account)
9. [Connect AWS](#9-connect-aws)
10. [Receiving email (inboxes)](#10-receiving-email-inboxes)
11. [Upgrading](#11-upgrading)
12. [Environment variable reference](#12-environment-variable-reference)
13. [Troubleshooting](#13-troubleshooting)

---

## 1. What you need

- **A Linux server** (or any machine that runs a Go binary) with a public HTTPS address. Amazon SNS delivers bounces, complaints, deliveries and received email to Sesame over HTTPS, so the app must be reachable from the internet with a valid TLS certificate. A small VPS (1 vCPU, 1 GB RAM) is enough to start.
- **A domain or subdomain** for the app, such as `mail.example.com`.
- **PostgreSQL.** Sesame is developed and tested on Postgres 18 and supports only Postgres. ⚠️ Older versions haven't been tested; the migrations use no version-specific SQL that we know of, so 15+ will most likely work.
- **An AWS account** with Amazon SES. New SES accounts start in the sandbox, where you can only send to verified addresses; [request production access](https://docs.aws.amazon.com/ses/latest/dg/request-production-access.html) before sending to real recipients.
- **To build:** Go 1.27 or newer and Node.js 22.18+ (or 24.11+). You can build on your laptop and copy the result to the server.

Redis, Reverb (WebSockets) and object storage are **not** required. Sesame keeps its sessions, cache and queue in Postgres.

## 2. How it fits together

A running install is one binary started three ways, plus Postgres:

| Process | Command | What it does |
| --- | --- | --- |
| Web server | `./app` | The app, the `/v1` API, the MCP server and the AWS webhooks |
| Queue worker | `./app queue:work` | Sends email, runs imports, wires up AWS regions and inboxes (workflows) |
| Scheduler | `./app schedule:run` every minute (cron) | Hourly and daily maintenance: requeue stuck sends, launch scheduled campaigns, refresh SES quotas, pause unhealthy senders, prune old events |

All jobs run on the `default` queue, so one worker process is enough. Real-time work (SES events, received mail, campaign feeding) is driven by SNS webhooks and queued jobs, not by the scheduler.

## 3. Build the app

```shell
git clone https://github.com/lcodes-dev/sesamemail.app.git sesame
cd sesame
npm ci
npm run build
GOOS=linux GOARCH=amd64 go build -trimpath -o app .
```

Drop `GOOS`/`GOARCH` if you build on the server itself. Use `GOARCH=arm64` for ARM servers.

The binary contains the Go code, migrations and views. It still reads two folders at runtime, so put these next to it on the server:

```
/opt/sesame/
├── app              # the binary
├── public/          # includes public/build from `npm run build`
├── storage/         # writable by the app user (template images, CSV imports, logs)
└── .env
```

Back up `storage/app` along with the database: uploaded template images live in `storage/app/public` and are served from `/storage`.

## 4. Configure the environment

Create `/opt/sesame/.env`. This is a complete self-hosted configuration; replace the values in angle brackets.

```ini
APP_NAME="Sesame Mail"
APP_ENV=production
APP_DEBUG=false
APP_KEY=<generated in the next step>
APP_URL=https://<mail.example.com>
SERVER_HOST=127.0.0.1
SERVER_PORT=8080

LOG_CHANNEL=stderr
LOG_LEVEL=info

DATABASE_URL=postgres://sesame:<password>@127.0.0.1:5432/sesame

# Required: the framework's own defaults (cookie sessions, in-memory cache, sync queue) don't suit Sesame.
SESSION_DRIVER=database
CACHE_STORE=database
QUEUE_CONNECTION=database
BROADCAST_CONNECTION=log
FILESYSTEM_DISK=local

# SaaS mode off: no sign-up, no public site, no billing, no admin area.
SAAS_ENABLED=false
# Leave BILLING unset. Without BILLING=creem every workspace can send and use every feature.

# AWS: Sesame talks to real AWS.
AWS_DRIVER=real
AWS_REGION=<eu-west-1>          # the default region for new workspaces
# This server's own AWS credentials (see section 9). Leave all three empty on an EC2 instance with a role.
SESAME_AWS_ACCESS_KEY_ID=
SESAME_AWS_SECRET_ACCESS_KEY=
AWS_PROFILE=
ALLOW_STATIC_KEYS=true

# Sesame's own mail: sign-in links, invitations, password resets, double opt-in confirmations.
MAIL_MAILER=ses                 # or smtp, or resend
AWS_DEFAULT_REGION=<eu-west-1>  # the SES region for the ses mailer
MAIL_FROM_ADDRESS=<sesame@example.com>
MAIL_FROM_NAME="${APP_NAME}"

# Optional: create the owner at first boot instead of through /setup (section 8).
ADMIN_EMAIL=
ADMIN_PASSWORD=
ADMIN_WORKSPACE=

# Optional: a support address shown in the user menu.
SUPPORT_EMAIL=
```

Generate the application key and paste it into `APP_KEY`:

```shell
./app key:generate --show
```

Keep this key safe and never change it: it encrypts stored AWS secret keys and external IDs, so a new key makes existing AWS connections unreadable.

**Sesame's own mail.** With `MAIL_MAILER=ses`, Sesame signs with `SESAME_AWS_*` keys when they're set, otherwise with the server's usual AWS credentials, and `MAIL_FROM_ADDRESS` must be verified in SES in `AWS_DEFAULT_REGION`. For SMTP, set `MAIL_MAILER=smtp` plus `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD` and `MAIL_SCHEME` (`smtps` for TLS on port 465, `smtp` to upgrade with STARTTLS). For Resend, set `MAIL_MAILER=resend` and `RESEND_API_KEY`.

## 5. Database and first run

Create the database and a user for it:

```sql
CREATE USER sesame WITH PASSWORD '<password>';
CREATE DATABASE sesame OWNER sesame;
```

Then run the migrations from `/opt/sesame`:

```shell
./app migrate --force
```

Run this on every upgrade too (section 11).

## 6. Run the server, worker and scheduler

Run the web server and the worker under systemd so they start at boot and restart if they stop.

`/etc/systemd/system/sesame-web.service`:

```ini
[Unit]
Description=Sesame Mail web
After=network.target postgresql.service

[Service]
User=sesame
WorkingDirectory=/opt/sesame
ExecStart=/opt/sesame/app
Restart=always
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

`/etc/systemd/system/sesame-worker.service`:

```ini
[Unit]
Description=Sesame Mail queue worker
After=network.target postgresql.service

[Service]
User=sesame
WorkingDirectory=/opt/sesame
ExecStart=/opt/sesame/app queue:work --concurrency=8
Restart=always
TimeoutStopSec=90

[Install]
WantedBy=multi-user.target
```

```shell
sudo systemctl daemon-reload
sudo systemctl enable --now sesame-web sesame-worker
```

Add the scheduler to the `sesame` user's crontab (`sudo crontab -u sesame -e`):

```cron
* * * * * cd /opt/sesame && ./app schedule:run >> /dev/null 2>&1
```

The scheduler's tasks run once an hour and once a day; the cron entry only has to fire every minute so they start on time.

Check the app is up with `curl http://127.0.0.1:8080/up`, which answers `200`.

## 7. Put HTTPS in front

The app listens on `127.0.0.1:8080`. Put a reverse proxy with a real certificate in front of it. With [Caddy](https://caddyserver.com), which gets the certificate for you, the whole config is:

```
mail.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

The hostname must match `APP_URL`: in production Sesame answers only requests for that host and its subdomains.

> ⚠️ **Known gap:** Sesame doesn't configure trusted proxies yet, so behind a reverse proxy the app sees the proxy's address as every visitor's IP (rate limits and audit logs), and URLs built from a request may start with `http://`. Webhook addresses come from `APP_URL`, so AWS wiring isn't affected as far as we can tell. A fix (a `TRUSTED_PROXIES` setting) is proposed.

## 8. Create the owner account

Open `https://mail.example.com`. A fresh install sends you to **/setup**, where you choose the owner's name, email, password and first workspace. The owner becomes the platform owner, and the workspace is created in `AWS_REGION`.

**/setup is open to anyone until the first account exists**, so finish it right after the app goes live. To skip the form, set `ADMIN_EMAIL`, `ADMIN_PASSWORD` and (optionally) `ADMIN_WORKSPACE` before the first visit; Sesame creates the owner on the first request. Remove `ADMIN_PASSWORD` from `.env` afterwards.

There's no public sign-up on a self-hosted install. Add teammates from **Settings → Team → Invite teammate**: they get an invitation email and set their own password. If someone is locked out and mail isn't working yet, print a password reset link for them on the server:

```shell
./app user:reset-link person@example.com
```

## 9. Connect AWS

Each workspace connects to an AWS account from **Settings → AWS**. On a self-hosted install there are up to three ways, and the page only shows the ones this server can offer.

### Option A: use this server's own AWS credentials (simplest)

Best when the workspace sends from the same AWS account the server runs in. Sesame uses the server's credentials directly, so there is nothing to create per workspace. This option appears only when SaaS mode is off and the server has AWS credentials, found in this order:

1. `SESAME_AWS_ACCESS_KEY_ID` and `SESAME_AWS_SECRET_ACCESS_KEY`
2. the profile `AWS_PROFILE` names in `~/.aws`
3. the AWS SDK's usual chain, such as an EC2 instance role or ECS task role

Give those credentials the Sesame policy. Download it from `https://<your host>/aws/iam-policy.json` (also linked on the connect page under **Use access keys instead**). In short it allows SES v2 identity, configuration set, suppression and send actions; SES receipt rules; `sns:CreateTopic`, `SetTopicAttributes`, `Subscribe` and `Unsubscribe` on topics named `sesame-*`; S3 on buckets named `sesame-inbound-*`; and `sts:GetCallerIdentity`.

The `SESAME_AWS_*` names are deliberate: the standard `AWS_ACCESS_KEY_ID` would also override credentials your host gives the SDK for its own services.

### Option B: an IAM role in another account

Use this when workspaces send from different AWS accounts. On the connect page, download the CloudFormation template, create the stack in the target account (it creates a role that trusts this server, with an external ID), then paste the stack's `RoleArn` output. The role trusts this server's own IAM identity (the user or role behind its credentials, as in option A), so the server needs credentials of its own, allowed `sts:AssumeRole` on the roles the stacks create (they're named `SesameAccess-…`, so `arn:aws:iam::*:role/SesameAccess-*` covers them). The server's own identity doesn't need any SES permissions in this setup. Don't delete or replace that IAM user or role later: every stack's trust policy names it.

**One-click setup (optional).** The hosted Sesame opens a pre-filled "Create stack" link in the AWS console and connects as soon as the stack finishes. To offer the same on your install, set `AWS_TEMPLATE_BUCKET` to an S3 bucket in `AWS_REGION` whose policy makes objects publicly readable, give the server `s3:PutObject` there plus SNS rights on the onboarding topic (`AWS_ONBOARDING_TOPIC`, default `sesame-onboarding`), and run once:

```shell
./app aws:publish-template
```

This uploads the template and subscribes the onboarding topic to `https://<your host>/webhooks/aws/onboarding`. Most single-team installs don't need it; options A and the manual role are enough.

### Option C: access keys

Create an IAM user, attach the Sesame policy, and paste its access key and secret. Sesame stores the secret encrypted with `APP_KEY`. Roles are safer because keys don't expire; set `ALLOW_STATIC_KEYS=false` to hide this option.

### After connecting

Pick the regions you send from. For each region Sesame creates a configuration set and an SNS topic named `sesame-…` in the connected account, and subscribes the topic to `https://<your host>/webhooks/ses/events/…`, so bounces and complaints reach Sesame within seconds. This is why the app must be publicly reachable over HTTPS. Existing SES identities in the account are never modified; use **Import from AWS** to bring them in.

Then add a sending domain and publish the DNS records Sesame shows: DKIM, a custom MAIL FROM sub-domain (MX and SPF) and DMARC. Sesame checks them every 30 seconds until they verify.

## 10. Receiving email (inboxes)

Inboxes use SES email receiving in the connected account, which is only available in [some AWS regions](https://docs.aws.amazon.com/general/latest/gr/ses.html#ses_inbound_endpoints). When you create the first inbox in a region, Sesame sets up the rest: an S3 bucket named `sesame-inbound-…` with a lifecycle rule, a receipt rule, and an SNS topic subscribed to `https://<your host>/webhooks/ses/inbound/…`.

Each address can receive mail in one of three ways, and you can switch between them per inbox:

- **Forward**: keep your current mail provider and forward the address to its `in.` sub-domain address. No MX changes.
- **Sub-domain**: people write straight to the `in.` address.
- **Direct**: point the domain's own MX record at SES so it receives every address on the domain. Only do this for a domain whose mail should all go to Sesame.

## 11. Upgrading

```shell
git pull
npm ci && npm run build
GOOS=linux GOARCH=amd64 go build -trimpath -o app .
# copy app and public/ to the server, then on the server:
./app migrate --force
sudo systemctl restart sesame-web
./app queue:restart      # the worker finishes its current jobs and systemd starts it on the new binary
```

**If `APP_URL` changes** (for example a new domain), the SNS subscriptions in every connected account still point at the old address. Re-point them all with:

```shell
./app aws:sync-webhooks
```

## 12. Environment variable reference

| Variable | Default | Notes |
| --- | --- | --- |
| `SAAS_ENABLED` | `false` | Keep `false` for self-hosting. `true` turns on public sign-up, the marketing site, the admin area and billing. |
| `APP_ENV` | | `production` on a server. |
| `APP_KEY` | | `./app key:generate --show`. Never change it after setup. |
| `APP_URL` | | The public HTTPS address. Used for webhooks and links in emails. |
| `APP_DEBUG` | | Always `false` in production. |
| `SERVER_HOST` / `SERVER_PORT` | `127.0.0.1` / `8000` | Where the binary listens. |
| `DATABASE_URL` | | Postgres connection URL. |
| `SESSION_DRIVER`, `CACHE_STORE`, `QUEUE_CONNECTION` | | Set all three to `database`. |
| `AWS_DRIVER` | `real` | `fake` is for development and refuses to run in production unless `ALLOW_FAKE_AWS=true`. |
| `AWS_REGION` | `eu-west-1` | Default region for new workspaces; also where the template bucket and onboarding topic live. |
| `SESAME_AWS_ACCESS_KEY_ID`, `SESAME_AWS_SECRET_ACCESS_KEY` | | This server's own AWS keys. Optional if `AWS_PROFILE` or an instance role provides credentials. |
| `AWS_PROFILE` | | A profile in `~/.aws` for the server's own credentials. |
| `ALLOW_STATIC_KEYS` | `true` | Whether workspaces may connect with pasted access keys. |
| `AWS_TEMPLATE_BUCKET` | | Optional. Enables one-click CloudFormation connect. |
| `AWS_ONBOARDING_TOPIC` | `sesame-onboarding` | Optional. Give each install that shares an AWS account and region its own name. |
| `MAIL_MAILER` | `log` | `ses`, `smtp` or `resend` for Sesame's own mail. `log` sends nothing. |
| `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME` | | Sender for Sesame's own mail. |
| `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_SCHEME` | | SMTP settings. |
| `RESEND_API_KEY` | | For `MAIL_MAILER=resend`. |
| `AWS_DEFAULT_REGION` | | SES region for `MAIL_MAILER=ses`. |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_WORKSPACE` | | Optional. Creates the owner on first visit instead of /setup. |
| `SUPPORT_EMAIL` | | Optional. Shown as a mailto link in the user menu. |
| `SENTRY_DSN` | | Optional. Sentry-compatible error tracking (Sentry, Bugsink, GlitchTip). Production only. |
| `BILLING`, `CREEM_*`, `PLANS_COMING_SOON` | | Hosted billing. Leave unset when self-hosting. |
| `SESAME_NEWSLETTER_LIST`, `SESAME_NEWSLETTER_FROM` | | Hosted site's newsletter. Ignored when SaaS mode is off. |

## 13. Troubleshooting

- **Bounces and deliveries never show up.** SNS can't reach the webhook. Check that `APP_URL` is the public HTTPS address, the certificate is valid, and `/webhooks/ses/events/…` isn't blocked by a firewall. Then run `./app aws:sync-webhooks`. The region's health card in **Settings → AWS** shows when the last event arrived.
- **Emails stay queued.** The worker isn't running: `systemctl status sesame-worker`.
- **Scheduled campaigns don't start, quotas look stale.** The cron entry for `schedule:run` is missing.
- **"AWS_DRIVER=fake only runs in the local and testing environments".** Set `AWS_DRIVER=real`.
- **Can't reach the app, `400 Bad Request`.** The request's host doesn't match `APP_URL`.
- **Option A (this server's credentials) isn't offered.** The server found no AWS credentials, or `SAAS_ENABLED` is `true`.
- **Sign-in and invitation emails don't arrive.** `MAIL_MAILER` is still `log` (emails are written to the log instead), or the from address isn't verified in SES.

## Not yet verified

- ⚠️ No one has followed this guide on a fresh server yet.
- ⚠️ Postgres versions older than 18 are untested.
- ⚠️ Trusted proxies aren't configured (section 7), which affects visitor IPs behind a reverse proxy.
- ⚠️ The one-click CloudFormation setup (`AWS_TEMPLATE_BUCKET`) has only been used on the hosted install; the exact S3 bucket policy and SNS permissions the server needs for it aren't written down here.
- ⚠️ `LICENSE.md` still holds the framework's MIT licence text, so Sesame's own licence isn't decided yet. The guide shouldn't name a licence until it is.
