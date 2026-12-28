# Self-hosting Sesame

Sesame sends email through Amazon SES in your own AWS account. A self-hosted install runs with Docker Compose, has no billing and no sign-up page: you create the owner account on first run and invite your team from Settings.

You need:

- **An AWS account.** Step 1 covers it.
- **A Linux server with Docker.** 1 GB of RAM is enough. To install Docker, follow [Docker's install guide](https://docs.docker.com/engine/install/).
- **A domain for Sesame,** such as `mail.yourdomain.com`. It can also be your domain itself, such as `yourdomain.com`. It must be served over **HTTPS** by a reverse proxy. AWS only sends delivery events to an `https` address. Coolify, Dokploy, your hosting panel, nginx, or a Cloudflare Tunnel all work. If you have none, [add Caddy](#no-proxy-yet-add-caddy) to the Compose file and it gets the certificate for you.

## 1. Prepare AWS (once, about 15 minutes)

1. **Create the account** at [aws.amazon.com](https://aws.amazon.com). You need a card and a phone number.
   - Choose the **Paid plan**. A Free plan account closes by itself 6 months after sign-up, or sooner when its credits run out, and your email stops with it. New-customer credits still apply on the Paid plan.
   - Turn on MFA for the root user, and don't create access keys for it.
2. **Optional: set a budget alert.** Go to Billing and Cost Management → Budgets → Create budget → Use a template → Monthly cost budget. Set it to, for example, $10, with your email address. Budgets are free.
3. **Optional: switch the SES pricing plan.** SES accounts created from July 21, 2026 start on the Essentials plan, at $0.16 per 1,000 emails. Sesame already tracks deliveries, bounces and complaints itself, so you can switch to the $0.10 à la carte price in the SES console under **Pricing plan**.

You don't create anything else in AWS by hand. Sesame's setup page connects the account and wires up SES for you.

**What it costs.** These are AWS's prices on December 20, 2026, and they may change:

| Item | Price |
| --- | --- |
| Outbound email | $0.10 per 1,000 à la carte, or $0.16 on Essentials. Attachments are $0.12 per GB. |
| Inbound email | $0.10 per 1,000, plus $0.09 per 1,000 chunks of 256 KB |
| SNS notifications to Sesame | The first 100,000 a month are free, then $0.60 per million |
| S3 for received mail (kept 1 year) | Cents |

For example, 20,000 emails a month cost about $2 à la carte, plus the server.

## 2. Start Sesame

On the server, make a folder with a `compose.yml` file:

```sh
mkdir sesame && cd sesame
nano compose.yml
```

Paste this into it, and change `APP_URL` to your domain:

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

Then start it:

```sh
docker compose up -d
```

That's the whole install. It runs two containers:

- **sesame**, which creates its encryption key on first start, migrates the database, then serves the app with its queue worker and scheduler on port 8000. It does the same on every start, so updates need nothing else.
- **postgres**, PostgreSQL 18. It only listens on a socket shared with Sesame, so it has no port and no password to manage.

Your data lives in Docker volumes, so it survives restarts, updates and `docker compose down`.

Now point your proxy at Sesame:

- **A proxy on the same server** (nginx, a hosting panel, Cloudflare Tunnel): send your domain to `http://127.0.0.1:8000`. The proxy must pass on the usual `X-Forwarded-For` and `X-Forwarded-Proto` headers, which they all do by default.
- **Coolify or Dokploy:** create a Docker Compose resource from the file above, remove the two `ports` lines, and set your domain on the `sesame` service, with port 8000.

### No proxy yet? Add Caddy

[Caddy](https://caddyserver.com) gets and renews the HTTPS certificate by itself. Point your domain's DNS **A record** at the server, open ports 80 and 443 in its firewall, then add this service under `services:` in `compose.yml`, with your domain:

```yaml
    caddy:
        image: caddy:2
        restart: unless-stopped
        command: caddy reverse-proxy --from mail.yourdomain.com --to sesame:8000
        ports:
            - '80:80'
            - '443:443'
            - '443:443/udp'
        volumes:
            - caddy:/data
```

and `caddy: {}` under `volumes:` at the bottom. Run `docker compose up -d` again.

## 3. Create your account

Open `https://mail.yourdomain.com`. Until someone has an account, Sesame sends every visitor to its setup page, so do this right after starting it. On the setup page:

1. **Create your account and workspace,** and pick the AWS region you'll send from. Choose the one closest to your recipients.
2. **Connect AWS.** Sesame shows a command to paste into [AWS CloudShell](https://console.aws.amazon.com/cloudshell/home). It creates a `sesame` IAM user with only the permissions Sesame needs and prints a key, which you paste back. If you put `SESAME_AWS_ACCESS_KEY_ID` and `SESAME_AWS_SECRET_ACCESS_KEY` in `compose.yml` beforehand, Sesame connects with them and skips this step.
3. **Add your sending domain** from the Overview, and add the DNS records Sesame shows you. Once the domain is verified, Sesame also sends its own mail through it, such as invitations and password resets, from `sesame@yourdomain`.
4. **Leave the SES sandbox.** New SES accounts start in a sandbox, which only sends to verified addresses, at most 200 a day. In Settings → AWS, choose **Request production access**. Sesame first checks what AWS reviewers look for (a verified domain with DKIM and DMARC, a live website with a privacy policy, bounce and complaint events arriving), then writes your answer from a few questions. Request one region at a time. AWS usually answers within a day, by email to the contact you give and in a case in AWS Support: reply there if it asks for more detail. Sesame emails you when AWS decides, and if it still hasn't after 3 days.

To check the install at any time, run `docker compose exec sesame sesame doctor`. It checks the URL, the database, setup, the AWS connection and each region's sandbox status, whether AWS events arrive, and who Sesame's own mail comes from, and tells you what to fix.

## Updating

```sh
docker compose pull && docker compose up -d
```

To stay on a version, change the image to `ghcr.io/lcodes-dev/sesamemail:1.0.0`, for example.

## Settings

Settings go under `environment:` of the `sesame` service in `compose.yml`. After changing one, run `docker compose up -d` again. Everything except `APP_URL` is optional.

| Setting | Default | What it does |
| --- | --- | --- |
| `APP_URL` | none, required | The `https` address Sesame answers on |
| `AWS_REGION` | `eu-west-1` | The region picked by default on the setup page |
| `SESAME_ALLOW_PRIVATE_URLS` | `false` | Let webhooks and link checks reach `http://` and private addresses, for apps on the same network as Sesame |
| `SPAMHAUS_DQS_KEY` | none | Adds Spamhaus to the block lists that dedicated IPs are checked against. It takes a [Data Query Service key](https://www.spamhaus.com/data-access/free-data-query-service/). |
| `GOOGLE_POSTMASTER_CLIENT_ID`, `GOOGLE_POSTMASTER_CLIENT_SECRET` | none | Shows your spam complaints at Gmail. Create an OAuth client in Google Cloud, turn on the Gmail Postmaster Tools API and add `APP_URL/postmaster/callback` as a redirect URI. |
| `SESAME_TRACKING_DOMAINS` | `false` | Lets links in your emails use your own domain. Sesame then needs `acm:RequestCertificate`, `acm:DescribeCertificate` and `cloudfront:CreateDistribution` in AWS too: download the policy again on the setup page and update your user or role. |
| `SESAME_AWS_ACCESS_KEY_ID`, `SESAME_AWS_SECRET_ACCESS_KEY` | none | AWS keys that the setup page connects automatically |
| `MAIL_FROM_ADDRESS` | `sesame@` your first verified domain | Sender of Sesame's own mail. It must be a verified sender in your workspace. |
| `MAIL_MAILER` | `sesame` | How Sesame sends its own mail. `sesame` sends through your workspace. You can also use `smtp`, `ses`, `resend` or `log`. |
| `APP_KEY` | generated into the `storage` volume | Encrypts stored AWS keys and signs links |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_WORKSPACE` | none | Create the owner on the first visit instead of on the setup page |

To keep secrets out of `compose.yml`, put them in a `.env` file next to it and refer to them, such as `SESAME_AWS_SECRET_ACCESS_KEY: ${SESAME_AWS_SECRET_ACCESS_KEY}`.

Keep `TRUSTED_PROXIES: '*'` only while nothing but your proxy can reach port 8000. The `127.0.0.1` in `ports` takes care of that.

## Backups

Back up the database and the encryption key. Without the key, Sesame can't read the AWS keys and messages it stored encrypted.

```sh
docker compose exec postgres pg_dump -U sesame sesame > sesame.sql
docker compose cp sesame:/app/storage/app.key app.key
```

## Deleting an account

To erase one person's account, for example on a GDPR erasure request, run:

```sh
docker compose exec sesame sesame user:delete --dry-run person@example.com
docker compose exec -it sesame sesame user:delete person@example.com
```

The dry run lists what goes: the user, their sessions and tokens, every workspace they alone own with all its contacts, lists, campaigns, templates, messages, events and audit log, and the stored files of those workspaces. Workspaces that have another owner stay, and only lose the user. Without `--dry-run`, the command shows the same list and asks before it deletes anything; `--force` skips the question. It refuses while a workspace has a live paid subscription, and for the platform's owner. It doesn't touch your AWS account: mail received into your S3 bucket stays there.

## Troubleshooting

- **The site doesn't load over HTTPS.** Check your proxy first: `curl -I http://127.0.0.1:8000` on the server should answer. With Caddy, check that the A record points at the server and that ports 80 and 443 are open, including in your cloud provider's firewall. `docker compose logs caddy` shows why a certificate failed.
- **Invitations or password resets don't arrive.** Until a domain is verified, Sesame can't send its own mail. When you invite someone, Settings shows the invite link to copy. To get into an account, run `docker compose exec sesame sesame user:reset-link you@example.com` for a one-hour reset link.
- **Emails never show as delivered, or no events arrive.** Sesame must be reachable on `https://` from the internet. After changing `APP_URL`, run `docker compose up -d`, and Sesame points AWS at the new address when it starts.
- **Logs:** `docker compose logs -f sesame`.
