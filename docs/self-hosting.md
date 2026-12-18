# Self-hosting Sesame

Sesame sends email through Amazon SES in your own AWS account. A self-hosted install runs with Docker Compose, has no billing and no sign-up page: you create the owner account on first run and invite your team from Settings.

You need:

- **An AWS account.** Step 1 covers it.
- **A Linux server with Docker,** reachable from the internet on ports 80 and 443. 1 GB of RAM is enough. To install Docker on Debian or Ubuntu, run `curl -fsSL https://get.docker.com | sudo sh`.
- **A domain for Sesame,** such as `mail.example.com`, with its DNS **A record** pointing at the server. Sesame must answer on HTTPS, because AWS only sends delivery events to an `https` address. The Compose file takes care of the certificate.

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

## 2. Start Sesame

On the server:

```sh
mkdir sesame && cd sesame
curl -fsSLO https://github.com/lcodes-dev/sesamemail.app/releases/latest/download/compose.yml
echo "APP_DOMAIN=mail.example.com" > .env
docker compose up -d
```

That's the whole install. It runs three containers:

- **sesame**, which creates its encryption key on first start, migrates the database, then serves the app with its queue worker and scheduler. It does the same on every start, so updates need nothing else.
- **postgres**, PostgreSQL 18. It only listens on a socket shared with Sesame, so it has no port and no password to manage.
- **caddy**, which gets and renews the HTTPS certificate for your domain.

Your data lives in Docker volumes, so it survives restarts, updates and `docker compose down`.

## 3. Open the setup link

```sh
docker compose exec sesame sesame setup:link
```

This prints a link like `https://mail.example.com/setup?code=…`. Only that link opens the setup page, so nobody else can claim your install. On the setup page:

1. **Create your account and workspace,** and pick the AWS region you'll send from. Choose the one closest to your recipients.
2. **Connect AWS.** Sesame shows a command to paste into [AWS CloudShell](https://console.aws.amazon.com/cloudshell/home). It creates a `sesame` IAM user with only the permissions Sesame needs and prints a key, which you paste back. If you put `SESAME_AWS_ACCESS_KEY_ID` and `SESAME_AWS_SECRET_ACCESS_KEY` in `.env` beforehand, Sesame connects with them and skips this step.
3. **Add your sending domain** from the Overview, and add the DNS records Sesame shows you. Once the domain is verified, Sesame also sends its own mail through it, such as invitations and password resets, from `sesame@yourdomain`.
4. **Leave the SES sandbox.** New SES accounts start in a sandbox, which only sends to verified addresses, at most 200 a day. In Settings → AWS, choose **Request production access**. AWS says it answers within 96 hours. If it asks for more detail, describe what you send, how people opt in, your volumes, and that Sesame handles bounces and complaints automatically.

To check the install at any time, run `docker compose exec sesame sesame doctor`. It checks the URL, the database, setup, the AWS connection and each region's sandbox status, whether AWS events arrive, and who Sesame's own mail comes from, and tells you what to fix.

## Updating

```sh
docker compose pull && docker compose up -d
```

To stay on a version, put `SESAME_VERSION=1.2.0` in `.env`.

## Settings

Everything except `APP_DOMAIN` is optional. Put settings in `.env` next to `compose.yml`, then run `docker compose up -d` again.

| Setting | Default | What it does |
| --- | --- | --- |
| `APP_DOMAIN` | none, required | The domain Sesame answers on |
| `SESAME_VERSION` | `latest` | The version to run, such as `1.2.0` |
| `AWS_REGION` | `eu-west-1` | The region picked by default on the setup page |
| `SESAME_AWS_ACCESS_KEY_ID`, `SESAME_AWS_SECRET_ACCESS_KEY` | none | AWS keys that the setup page connects automatically |
| `MAIL_FROM_ADDRESS` | `sesame@` your first verified domain | Sender of Sesame's own mail. It must be a verified sender in your workspace. |
| `MAIL_MAILER` | `sesame` | How Sesame sends its own mail. `sesame` sends through your workspace. You can also use `smtp`, `ses`, `resend` or `log`. |
| `APP_KEY` | generated into the `storage` volume | Encrypts stored AWS keys and signs links |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_WORKSPACE` | none | Create the owner on the first visit instead of with the setup link |

**Already running a reverse proxy on the server?** Remove the `caddy` service from `compose.yml`, add `ports: ['127.0.0.1:8000:8000']` to the `sesame` service, and point your proxy at `http://127.0.0.1:8000`.

## Backups

Back up the database and the encryption key. Without the key, Sesame can't read the AWS keys and messages it stored encrypted.

```sh
docker compose exec postgres pg_dump -U sesame sesame > sesame.sql
docker compose cp sesame:/app/storage/app.key app.key
```

## Troubleshooting

- **The setup page asks for a link.** Run `docker compose exec sesame sesame setup:link`.
- **The site doesn't load over HTTPS.** Check that the A record points at the server and that ports 80 and 443 are open, including in your cloud provider's firewall. `docker compose logs caddy` shows why a certificate failed.
- **Invitations or password resets don't arrive.** Until a domain is verified, Sesame can't send its own mail. When you invite someone, Settings shows the invite link to copy. To get into an account, run `docker compose exec sesame sesame user:reset-link you@example.com` for a one-hour reset link.
- **Emails never show as delivered, or no events arrive.** Sesame must be reachable on `https://` from the internet. After changing `APP_DOMAIN`, run `docker compose up -d`, and Sesame points AWS at the new address when it starts.
- **Logs:** `docker compose logs -f sesame`.
