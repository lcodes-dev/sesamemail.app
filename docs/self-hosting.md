# Self-hosting Sesame

Sesame sends email through Amazon SES in your own AWS account. A self-hosted install has no billing and no sign-up page. You create the owner account on first run and invite your team from Settings.

You need:

- **An AWS account.** Step 1 below covers it.
- **A domain for Sesame**, such as `mail.example.com`, whose DNS you can change. It must answer on HTTPS, because AWS only sends delivery events to an `https` address.
- **Somewhere to run it.** Pick one: a Debian or Ubuntu server (1 GB of RAM is enough), any server with Docker, or Laravel Cloud.

The whole setup takes four steps.

## 1. Prepare AWS (once, about 15 minutes)

1. **Create the account** at [aws.amazon.com](https://aws.amazon.com). You need a card and a phone number.
   - Choose the **Paid plan**. A Free plan account closes by itself 6 months after sign-up, or sooner when its credits run out, and your email stops with it. New-customer credits still apply on the Paid plan.
   - Turn on MFA for the root user, and don't create access keys for it.
2. **Set a budget alert.** Go to Billing and Cost Management → Budgets → Create budget → Use a template → Monthly cost budget. Set it to, for example, $10, with your email address. Budgets are free.
3. **Optional: switch the SES pricing plan.** SES accounts created from July 21, 2026 start on the Essentials plan, at $0.16 per 1,000 emails. Sesame already tracks deliveries, bounces and complaints itself, so you can switch to the $0.10 à la carte price in the SES console under **Pricing plan**.

You don't create anything else in AWS by hand. Sesame's setup page connects the account and wires up SES for you.

**What it costs:**

| Item | Price |
| --- | --- |
| Outbound email | $0.10 per 1,000 à la carte, or $0.16 on Essentials. Attachments are $0.12 per GB. |
| Inbound email | $0.10 per 1,000, plus $0.09 per 1,000 chunks of 256 KB |
| SNS notifications to Sesame | The first 100,000 a month are free, then $0.60 per million |
| S3 for received mail (kept 30 days) | Cents |

For example, 20,000 emails a month cost about $2 à la carte, plus the server.

## 2. Install Sesame

First, point your domain's DNS **A record** at the server (on Laravel Cloud, follow Cloud's custom domain steps instead). Then pick one of these three options.

### Option A: one command on a Debian or Ubuntu server

```sh
curl -fsSL https://raw.githubusercontent.com/lcodes-dev/sesamemail.app/main/deploy/install.sh | sudo sh -s -- --domain mail.example.com
```

This downloads the latest release into `/opt/sesame` and runs `sesame setup`, which:

- writes `/opt/sesame/.env` with your domain,
- creates a `sesame` system user,
- installs PostgreSQL and creates its database, unless `.env` already has a `DATABASE_URL`,
- installs Caddy, which gets and renews the HTTPS certificate, unless ports 80 and 443 are already taken (pass `--no-proxy` to use your own proxy and point it at `127.0.0.1:8000`),
- installs and starts the `sesame` systemd service,
- prints a check of the install and the setup link.

**To update,** run the same command again. Your `.env` file, your data and the `storage` folder are kept. To pin a version, set `SESAME_VERSION=v1.2.0` before `sh`.

### Option B: Docker Compose

```sh
mkdir sesame && cd sesame
curl -fsSLO https://github.com/lcodes-dev/sesamemail.app/releases/latest/download/compose.yml
echo "APP_DOMAIN=mail.example.com" > .env
docker compose up -d
docker compose logs sesame
```

This runs three containers: Sesame, Caddy for HTTPS, and PostgreSQL 18. The logs show the setup link. To add a setting from the reference below, put it in a `sesame.env` file next to `compose.yml`.

**To update,** run `docker compose pull && docker compose up -d`.

### Option C: Laravel Cloud

1. Create an application from this repository, and attach a PostgreSQL database.
2. Set `SAAS_ENABLED=false` (the default) and leave `BILLING` unset. Cloud sets `APP_URL`, `APP_KEY` and the database for you.
3. Set the deploy command to `migrate --force`, add a worker running `queue:work --concurrency=8`, and turn on the scheduler.
4. Deploy, then run `setup:link` from Cloud's command runner to get the setup link.

Don't use `start` or `setup` on Cloud. Cloud runs the web, queue and scheduler processes itself, and both commands refuse to run there.

## 3. Open the setup link

The link looks like `https://mail.example.com/setup?code=…`, and only it opens the setup page, so nobody else can claim your install. If you lose it, print it again with `sesame setup:link`: for example `sudo -u sesame /opt/sesame/sesame setup:link`, or `docker compose exec sesame /app/sesame setup:link`.

On the setup page:

1. **Create your account and workspace,** and pick the AWS region you'll send from. Choose the one closest to your recipients.
2. **Connect AWS.** If the server already has AWS credentials (an EC2 instance role, or `SESAME_AWS_ACCESS_KEY_ID` and `SESAME_AWS_SECRET_ACCESS_KEY`), Sesame connects with them straight away. Otherwise it shows a command to paste into [AWS CloudShell](https://console.aws.amazon.com/cloudshell/home). The command creates a `sesame` IAM user with only the permissions Sesame needs and prints a key, which you paste back.
3. **Add your sending domain** from the Overview, and add the DNS records Sesame shows you. Once the domain is verified, Sesame also uses it for its own mail, such as invitations and password resets, sent from `sesame@yourdomain`.
4. **Leave the SES sandbox.** New SES accounts start in a sandbox, which only sends to verified addresses, at most 200 a day. In Settings → AWS, choose **Request production access**. AWS says it answers within 96 hours. If it asks for more detail, describe what you send, how people opt in, your volumes, and that Sesame handles bounces and complaints automatically.

## 4. Check the install

```sh
sudo -u sesame /opt/sesame/sesame doctor          # Option A
docker compose exec sesame /app/sesame doctor     # Option B
```

`doctor` checks the URL, the database, setup, the AWS connection and each region's sandbox status, whether AWS events are arriving, and who Sesame's own mail is sent from. It tells you what to fix.

## Settings reference

Everything here is optional. Set it in `.env` (Option A), `sesame.env` (Option B), or Cloud's environment (Option C).

| Setting | Default | What it does |
| --- | --- | --- |
| `APP_URL` | set by `setup`, Compose or Cloud | The `https` address people and AWS reach Sesame at |
| `DATABASE_URL` | set by `setup` or Compose | PostgreSQL connection |
| `APP_KEY` | generated into `storage/app.key` | Encrypts stored AWS keys and signs links. Keep it, together with your database backups. |
| `AWS_REGION` | `eu-west-1` | Region picked by default on the setup page |
| `SESAME_AWS_ACCESS_KEY_ID`, `SESAME_AWS_SECRET_ACCESS_KEY` | none | The server's own AWS credentials, which the setup page connects automatically |
| `MAIL_MAILER` | `sesame` | How Sesame sends its own mail. `sesame` sends through your workspace. You can also use `smtp`, `ses`, `resend` or `log`. |
| `MAIL_FROM_ADDRESS` | `sesame@` your first verified domain | Sender of Sesame's own mail. It must be a verified sender in your workspace. |
| `TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` (`*` in Compose) | Proxies whose forwarded headers are trusted |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_WORKSPACE` | none | Create the owner at first start instead of on the setup page |
| `SERVER_HOST`, `SERVER_PORT` | `127.0.0.1`, `8000` (`0.0.0.0` in Docker) | Where `start` listens |
| `SESSION_DRIVER`, `CACHE_STORE` | `database` | Standard Laravel settings, for example `redis` |

`sesame start --workers 8` runs more queued jobs at once. The default is 4.

## Backups

Back up the PostgreSQL database and the application key, which is `storage/app.key` unless you set `APP_KEY`. Without the key, Sesame can't read the AWS keys and messages it stored encrypted.

- Option A: `sudo -u sesame pg_dump sesame > sesame.sql`, plus `/opt/sesame/storage/app.key`.
- Option B: `docker compose exec postgres pg_dump -U sesame sesame > sesame.sql`, plus `docker compose cp sesame:/app/storage/app.key .`.

## Troubleshooting

- **The setup page asks for a link.** Print it with `sesame setup:link`.
- **Invitations or password resets don't arrive.** Until a domain is verified, Sesame can't send its own mail. When you invite someone, Settings shows the invite link to copy. To get into an account, run `sesame user:reset-link you@example.com` for a one-hour reset link.
- **Emails never show as delivered, or no events arrive.** `APP_URL` must be `https` and reachable from the internet. If you changed the domain, restart Sesame, or run `sesame aws:sync-webhooks`, to point AWS at the new address.
- **Logs:** `journalctl -u sesame -f` for Option A, or `docker compose logs -f sesame` for Option B.
