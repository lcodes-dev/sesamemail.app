import { Fragment, useEffect, useState } from 'react';

import compose from '../../../../deploy/compose.yml?raw';

import { CopyButton } from '@/components/site/CopyButton';
import { githubUrl } from '@/components/site/GitHub';
import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

const caddy = `    caddy:
        image: caddy:2
        restart: unless-stopped
        command: caddy reverse-proxy --from mail.yourdomain.com --to sesame:8000
        ports:
            - '80:80'
            - '443:443'
            - '443:443/udp'
        volumes:
            - caddy:/data`;

const toc = [
    { id: 'need', n: '·', label: 'What you need' },
    { id: 's1', n: '1', label: 'Prepare AWS' },
    { id: 's2', n: '2', label: 'Start Sesame' },
    { id: 'caddy', n: '', label: 'No proxy yet? Add Caddy' },
    { id: 's3', n: '3', label: 'Create your account' },
    { id: 'updating', n: '·', label: 'Updating' },
    { id: 'settings', n: '·', label: 'Settings' },
    { id: 'backups', n: '·', label: 'Backups' },
    { id: 'troubleshooting', n: '·', label: 'Troubleshooting' },
];

// Colours a line of YAML the way the design does: comments, keys, quoted strings and the domain to change.
function yamlLine(line: string) {
    const comment = line.match(/^(\s*)(#.*)$/);
    if (comment) {
        return (
            <>
                {comment[1]}
                <span className="c">{comment[2]}</span>
            </>
        );
    }
    const [, indent, dash, key, rest] = line.match(/^(\s*)(- )?(?:([\w-]+:)(?=\s|$))?(.*)$/) ?? [];
    const hash = rest.indexOf(' # ');
    const value = hash >= 0 ? rest.slice(0, hash) : rest;
    const parts = value.split(/('[^']*'|https:\/\/mail\.yourdomain\.com|mail\.yourdomain\.com)/);

    return (
        <>
            {indent}
            {dash}
            {key && <span className="k">{key}</span>}
            {parts.map((part, i) =>
                part.startsWith("'") ? (
                    <span key={i} className="s">
                        {part}
                    </span>
                ) : part.includes('mail.yourdomain.com') ? (
                    <span key={i} className="p">
                        {part}
                    </span>
                ) : (
                    part
                ),
            )}
            {hash >= 0 && <span className="c">{rest.slice(hash)}</span>}
        </>
    );
}

function Code({ lang, yaml, children, id }: { lang: string; yaml?: boolean; children: string; id?: string }) {
    const lines = children.split('\n');

    return (
        <div className="code" id={id}>
            <div className="code-bar">
                <span className="lang">{lang}</span>
                <CopyButton />
            </div>
            <pre>
                {yaml
                    ? lines.map((line, i) => (
                          <Fragment key={i}>
                              {yamlLine(line)}
                              {i < lines.length - 1 && '\n'}
                          </Fragment>
                      ))
                    : children}
            </pre>
        </div>
    );
}

function Callout({ kind, icon, children }: { kind: 'note' | 'imp'; icon: string; children: React.ReactNode }) {
    return (
        <div className={`doc-callout ${kind}`}>
            <span className="ci">
                <HeroIcon name={icon} variant="micro" />
            </span>
            <div className="ct">{children}</div>
        </div>
    );
}

function Section({
    id,
    n,
    icon,
    title,
    children,
}: {
    id: string;
    n?: string;
    icon?: string;
    title: React.ReactNode;
    children: React.ReactNode;
}) {
    return (
        <section className="ds" id={id}>
            <h2>
                {icon ? (
                    <span className="n i">
                        <HeroIcon name={icon} variant="micro" />
                    </span>
                ) : (
                    <span className="n">{n}</span>
                )}
                {title}
            </h2>
            {children}
        </section>
    );
}

function Trouble({ title, logs, children }: { title: string; logs?: boolean; children: React.ReactNode }) {
    return (
        <div className={logs ? 'tr logs' : 'tr'}>
            <h4>
                <HeroIcon name={logs ? 'document-text' : 'exclamation-circle'} variant="micro" />
                {title}
            </h4>
            <p>{children}</p>
        </div>
    );
}

function useActiveSection() {
    const [active, setActive] = useState('need');

    useEffect(() => {
        const sections = toc
            .map(({ id }) => document.getElementById(id))
            .filter((el): el is HTMLElement => el !== null);
        const update = () => {
            let current = sections[0]?.id ?? 'need';
            for (const section of sections) {
                if (section.getBoundingClientRect().top < 140) {
                    current = section.id;
                }
            }
            setActive(current);
        };
        update();
        window.addEventListener('scroll', update, { passive: true });

        return () => window.removeEventListener('scroll', update);
    }, []);

    return active;
}

export default function SelfHosting() {
    const active = useActiveSection();

    return (
        <SiteLayout page="selfhosting" newsletter={false}>
            <div className="wrap">
                <div id="doc">
                    <aside id="toc">
                        <p className="toc-label">On this page</p>
                        <nav className="toc-list" aria-label="On this page">
                            {toc.map(({ id, n, label }) => (
                                <a
                                    key={id}
                                    href={`#${id}`}
                                    className={
                                        `${n ? '' : 'sub-item '}${active === id ? 'on' : ''}`.trim() || undefined
                                    }
                                >
                                    {n && <b>{n}</b>}
                                    {label}
                                </a>
                            ))}
                        </nav>
                        <div className="toc-meta">
                            <a href={githubUrl}>
                                <HeroIcon name="code-bracket" variant="micro" />
                                Source on GitHub
                            </a>
                            <a href={`${githubUrl}/edit/main/docs/self-hosting.md`}>
                                <HeroIcon name="pencil-square" variant="micro" />
                                Edit this page
                            </a>
                        </div>
                    </aside>
                    <article id="article">
                        <section id="doc-intro">
                            <div className="crumbs">
                                <span>Self-host</span>
                                <HeroIcon name="chevron-right" variant="micro" />
                                <span>Docker Compose</span>
                            </div>
                            <h1 className="doc-h1">Self-hosting Sesame</h1>
                            <p className="lead">
                                Sesame sends email through Amazon SES in your own AWS account. A self-hosted install
                                runs with Docker Compose, has no billing and no sign-up page: you create the owner
                                account on first run and invite your team from Settings.
                            </p>
                            <div id="need">
                                <p className="need-label">You need</p>
                                <div className="glance need">
                                    <div className="gl">
                                        <h4>
                                            <i style={{ background: '#dc9a12' }} />
                                            An AWS account
                                        </h4>
                                        <p>Step 1 covers it.</p>
                                    </div>
                                    <div className="gl">
                                        <h4>
                                            <i style={{ background: '#8fb6e4' }} />A Linux server with Docker
                                        </h4>
                                        <p>1 GB of RAM is enough.</p>
                                    </div>
                                    <div className="gl">
                                        <h4>
                                            <i style={{ background: '#9ccb8a' }} />A domain for Sesame
                                        </h4>
                                        <p>
                                            Such as <code>mail.yourdomain.com</code>, or <code>yourdomain.com</code>{' '}
                                            itself, served over HTTPS by a reverse proxy.
                                        </p>
                                    </div>
                                </div>
                                <p>
                                    To install Docker, follow{' '}
                                    <a className="ln" href="https://docs.docker.com/engine/install/">
                                        Docker's install guide
                                    </a>
                                    .
                                </p>
                                <p>
                                    AWS only sends delivery events to an <code>https</code> address. Coolify, Dokploy,
                                    your hosting panel, nginx, or a Cloudflare Tunnel all work. If you have none,{' '}
                                    <a className="ln" href="#caddy">
                                        add Caddy
                                    </a>{' '}
                                    to the Compose file and it gets the certificate for you.
                                </p>
                            </div>
                        </section>

                        <Section
                            id="s1"
                            n="1"
                            title={
                                <>
                                    Prepare AWS <span className="h2-note">(once, about 15 minutes)</span>
                                </>
                            }
                        >
                            <ol className="ol">
                                <li>
                                    <strong>
                                        Create the account at{' '}
                                        <a className="ln" href="https://aws.amazon.com">
                                            aws.amazon.com
                                        </a>
                                        .
                                    </strong>{' '}
                                    You need a card and a phone number.
                                    <ul className="sub">
                                        <li>
                                            Choose the Paid plan. A Free plan account closes by itself 6 months after
                                            sign-up, or sooner when its credits run out, and your email stops with it.
                                            New-customer credits still apply on the Paid plan.
                                        </li>
                                        <li>Turn on MFA for the root user, and don't create access keys for it.</li>
                                    </ul>
                                </li>
                                <li>
                                    <strong>Optional: set a budget alert.</strong> Go to{' '}
                                    <strong>
                                        Billing and Cost Management → Budgets → Create budget → Use a template → Monthly
                                        cost budget
                                    </strong>
                                    . Set it to, for example, $10, with your email address. Budgets are free.
                                </li>
                                <li>
                                    <strong>Optional: switch the SES pricing plan.</strong> SES accounts created from
                                    July 21, 2026 start on the Essentials plan, at $0.16 per 1,000 emails. Sesame
                                    already tracks deliveries, bounces and complaints itself, so you can switch to the
                                    $0.10 à la carte price in the SES console under <strong>Pricing plan</strong>.
                                </li>
                            </ol>
                            <Callout kind="note" icon="sparkles">
                                <p>
                                    You don't create anything else in AWS by hand. Sesame's setup page connects the
                                    account and wires up SES for you.
                                </p>
                            </Callout>
                            <h3>What it costs</h3>
                            <p>These are AWS's prices on December 20, 2026, and they may change.</p>
                            <div className="tbl" id="cost-table">
                                <table>
                                    <thead>
                                        <tr>
                                            <th style={{ width: '290px' }}>Item</th>
                                            <th>Price</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        <tr>
                                            <td className="k">Outbound email</td>
                                            <td>
                                                $0.10 per 1,000 à la carte, or $0.16 on Essentials. Attachments are
                                                $0.12 per GB.
                                            </td>
                                        </tr>
                                        <tr>
                                            <td className="k">Inbound email</td>
                                            <td>$0.10 per 1,000, plus $0.09 per 1,000 chunks of 256 KB</td>
                                        </tr>
                                        <tr>
                                            <td className="k">SNS notifications to Sesame</td>
                                            <td>The first 100,000 a month are free, then $0.60 per million</td>
                                        </tr>
                                        <tr>
                                            <td className="k">S3 for received mail (kept 30 days)</td>
                                            <td>Cents</td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                            <p className="cost-eg">
                                For example, 20,000 emails a month cost about $2 à la carte, plus the server.
                            </p>
                        </Section>

                        <Section id="s2" n="2" title="Start Sesame">
                            <p>
                                On the server, make a folder with a <code>compose.yml</code> file:
                            </p>
                            <Code lang="sh">{'mkdir sesame && cd sesame\nnano compose.yml'}</Code>
                            <p>
                                Paste this into it, and change <code>APP_URL</code> to your domain:
                            </p>
                            <Code lang="compose.yml" yaml id="compose-file">
                                {compose.trimEnd()}
                            </Code>
                            <p>Then start it:</p>
                            <Code lang="sh">docker compose up -d</Code>
                            <p>
                                <strong>That's the whole install.</strong> It runs two containers:
                            </p>
                            <div className="tbl" id="containers-table">
                                <table>
                                    <tbody>
                                        <tr>
                                            <td className="k" style={{ width: '150px' }}>
                                                <span className="proc-dot" style={{ background: '#dc9a12' }} />
                                                sesame
                                            </td>
                                            <td>
                                                Creates its encryption key on first start, migrates the database, then
                                                serves the app with its queue worker and scheduler on port 8000. It does
                                                the same on every start, so updates need nothing else.
                                            </td>
                                        </tr>
                                        <tr>
                                            <td className="k">
                                                <span className="proc-dot" style={{ background: '#8fb6e4' }} />
                                                postgres
                                            </td>
                                            <td>
                                                PostgreSQL 18. It only listens on a socket shared with Sesame, so it has
                                                no port and no password to manage.
                                            </td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                            <p>
                                Your data lives in Docker volumes, so it survives restarts, updates and{' '}
                                <code>docker compose down</code>.
                            </p>
                            <h3>Now point your proxy at Sesame</h3>
                            <div className="modes two" id="proxy-options">
                                <div className="mode">
                                    <h4>
                                        <span style={{ background: '#b7dcd3' }}>
                                            <HeroIcon name="server" variant="micro" />
                                        </span>
                                        A proxy on the same server
                                    </h4>
                                    <p className="mode-sub">nginx, a hosting panel, Cloudflare Tunnel</p>
                                    Send your domain to <code>http://127.0.0.1:8000</code>. The proxy must pass on the
                                    usual <code>X-Forwarded-For</code> and <code>X-Forwarded-Proto</code> headers, which
                                    they all do by default.
                                </div>
                                <div className="mode">
                                    <h4>
                                        <span style={{ background: '#dccbe8' }}>
                                            <HeroIcon name="squares-2x2" variant="micro" />
                                        </span>
                                        Coolify or Dokploy
                                    </h4>
                                    Create a Docker Compose resource from the file above, remove the two{' '}
                                    <code>ports</code> lines, and set your domain on the <code>sesame</code> service,
                                    with port 8000.
                                </div>
                            </div>
                            <h3 id="caddy">No proxy yet? Add Caddy</h3>
                            <p>
                                <a className="ln" href="https://caddyserver.com">
                                    Caddy
                                </a>{' '}
                                gets and renews the HTTPS certificate by itself. Point your domain's DNS A record at the
                                server, open ports 80 and 443 in its firewall, then add this service under{' '}
                                <code>services:</code> in <code>compose.yml</code>, with your domain:
                            </p>
                            <Code lang="compose.yml" yaml>
                                {caddy}
                            </Code>
                            <p>
                                and <code>caddy: {'{}'}</code> under <code>volumes:</code> at the bottom. Run{' '}
                                <code>docker compose up -d</code> again.
                            </p>
                        </Section>

                        <Section id="s3" n="3" title="Create your account">
                            <p>
                                Open <code>https://mail.yourdomain.com</code>.
                            </p>
                            <Callout kind="imp" icon="clock">
                                <p>
                                    <strong>
                                        Until someone has an account, Sesame sends every visitor to its setup page,
                                    </strong>{' '}
                                    so do this right after starting it.
                                </p>
                            </Callout>
                            <p>On the setup page:</p>
                            <ol className="ol">
                                <li>
                                    <strong>Create your account and workspace,</strong> and pick the AWS region you'll
                                    send from. Choose the one closest to your recipients.
                                </li>
                                <li>
                                    <strong>Connect AWS.</strong> Sesame shows a command to paste into AWS CloudShell.
                                    It creates a <code>sesame</code> IAM user with only the permissions Sesame needs and
                                    prints a key, which you paste back. If you put <code>SESAME_AWS_ACCESS_KEY_ID</code>{' '}
                                    and <code>SESAME_AWS_SECRET_ACCESS_KEY</code> in <code>compose.yml</code>{' '}
                                    beforehand, Sesame connects with them and skips this step.
                                </li>
                                <li>
                                    <strong>Add your sending domain</strong> from the Overview, and add the DNS records
                                    Sesame shows you. Once the domain is verified, Sesame also sends its own mail
                                    through it, such as invitations and password resets, from{' '}
                                    <code>sesame@yourdomain</code>.
                                </li>
                                <li>
                                    <strong>Leave the SES sandbox.</strong> New SES accounts start in a sandbox, which
                                    only sends to verified addresses, at most 200 a day. In{' '}
                                    <strong>Settings → AWS</strong>, choose <strong>Request production access</strong>.
                                    AWS says it answers within 96 hours. If it asks for more detail, describe what you
                                    send, how people opt in, your volumes, and that Sesame handles bounces and
                                    complaints automatically.
                                </li>
                            </ol>
                            <div className="doc-callout note" id="doctor">
                                <span className="ci">
                                    <HeroIcon name="check-circle" variant="micro" />
                                </span>
                                <div className="ct">
                                    <p>To check the install at any time, run:</p>
                                    <Code lang="sh">docker compose exec sesame sesame doctor</Code>
                                    <p>
                                        It checks the URL, the database, setup, the AWS connection and each region's
                                        sandbox status, whether AWS events arrive, and who Sesame's own mail comes from,
                                        and tells you what to fix.
                                    </p>
                                </div>
                            </div>
                        </Section>

                        <Section id="updating" icon="arrow-path" title="Updating">
                            <Code lang="sh">docker compose pull && docker compose up -d</Code>
                            <p>
                                To stay on a version, change the image to{' '}
                                <code>ghcr.io/lcodes-dev/sesamemail:1.0.0</code>, for example.
                            </p>
                        </Section>

                        <Section id="settings" icon="adjustments-horizontal" title="Settings">
                            <p>
                                Settings go under <code>environment:</code> of the <code>sesame</code> service in{' '}
                                <code>compose.yml</code>. After changing one, run <code>docker compose up -d</code>{' '}
                                again. Everything except <code>APP_URL</code> is optional.
                            </p>
                            <div className="tbl" id="settings-table">
                                <table>
                                    <thead>
                                        <tr>
                                            <th>Setting</th>
                                            <th>Default</th>
                                            <th>What it does</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        <tr>
                                            <td className="v">APP_URL</td>
                                            <td className="d">
                                                <strong>none, required</strong>
                                            </td>
                                            <td>
                                                The <code>https</code> address Sesame answers on
                                            </td>
                                        </tr>
                                        <tr>
                                            <td className="v">AWS_REGION</td>
                                            <td className="d">
                                                <code>eu-west-1</code>
                                            </td>
                                            <td>The region picked by default on the setup page</td>
                                        </tr>
                                        <tr>
                                            <td className="v">
                                                SESAME_AWS_ACCESS_KEY_ID, SESAME_AWS_SECRET_ACCESS_KEY
                                            </td>
                                            <td className="d">none</td>
                                            <td>AWS keys that the setup page connects automatically</td>
                                        </tr>
                                        <tr>
                                            <td className="v">MAIL_FROM_ADDRESS</td>
                                            <td className="d">
                                                <code>sesame@</code> your first verified domain
                                            </td>
                                            <td>
                                                Sender of Sesame's own mail. It must be a verified sender in your
                                                workspace.
                                            </td>
                                        </tr>
                                        <tr>
                                            <td className="v">MAIL_MAILER</td>
                                            <td className="d">
                                                <code>sesame</code>
                                            </td>
                                            <td>
                                                How Sesame sends its own mail. <code>sesame</code> sends through your
                                                workspace. You can also use <code>smtp</code>, <code>ses</code>,{' '}
                                                <code>resend</code> or <code>log</code>.
                                            </td>
                                        </tr>
                                        <tr>
                                            <td className="v">APP_KEY</td>
                                            <td className="d">
                                                generated into the <code>storage</code> volume
                                            </td>
                                            <td>Encrypts stored AWS keys and signs links</td>
                                        </tr>
                                        <tr>
                                            <td className="v">ADMIN_EMAIL, ADMIN_PASSWORD, ADMIN_WORKSPACE</td>
                                            <td className="d">none</td>
                                            <td>Create the owner on the first visit instead of on the setup page</td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                            <p>
                                To keep secrets out of <code>compose.yml</code>, put them in a <code>.env</code> file
                                next to it and refer to them, such as{' '}
                                <code>
                                    SESAME_AWS_SECRET_ACCESS_KEY: ${'{'}SESAME_AWS_SECRET_ACCESS_KEY{'}'}
                                </code>
                                .
                            </p>
                            <Callout kind="imp" icon="shield-check">
                                <p>
                                    Keep <code>TRUSTED_PROXIES: '*'</code> only while nothing but your proxy can reach
                                    port 8000. The <code>127.0.0.1</code> in <code>ports</code> takes care of that.
                                </p>
                            </Callout>
                        </Section>

                        <Section id="backups" icon="archive-box" title="Backups">
                            <p>
                                Back up the database and the encryption key. Without the key, Sesame can't read the AWS
                                keys and messages it stored encrypted.
                            </p>
                            <Code lang="sh">
                                {
                                    'docker compose exec postgres pg_dump -U sesame sesame > sesame.sql\ndocker compose cp sesame:/app/storage/app.key app.key'
                                }
                            </Code>
                        </Section>

                        <Section id="troubleshooting" icon="wrench-screwdriver" title="Troubleshooting">
                            <div className="trouble">
                                <Trouble title="The site doesn't load over HTTPS.">
                                    Check your proxy first: <code>curl -I http://127.0.0.1:8000</code> on the server
                                    should answer. With Caddy, check that the A record points at the server and that
                                    ports 80 and 443 are open, including in your cloud provider's firewall.{' '}
                                    <code>docker compose logs caddy</code> shows why a certificate failed.
                                </Trouble>
                                <Trouble title="Invitations or password resets don't arrive.">
                                    Until a domain is verified, Sesame can't send its own mail. When you invite someone,
                                    Settings shows the invite link to copy. To get into an account, run{' '}
                                    <code>docker compose exec sesame sesame user:reset-link you@example.com</code> for a
                                    one-hour reset link.
                                </Trouble>
                                <Trouble title="Emails never show as delivered, or no events arrive.">
                                    Sesame must be reachable on <code>https://</code> from the internet. After changing{' '}
                                    <code>APP_URL</code>, run <code>docker compose up -d</code>, and Sesame points AWS
                                    at the new address when it starts.
                                </Trouble>
                                <Trouble title="Logs" logs>
                                    <code>docker compose logs -f sesame</code>
                                </Trouble>
                            </div>
                        </Section>
                    </article>
                </div>
            </div>
        </SiteLayout>
    );
}
