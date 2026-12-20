import compose from '../../../../deploy/compose.yml?raw';

import { CopyButton } from '@/components/site/CopyButton';
import SiteLayout from '@/layouts/SiteLayout';

const guide = 'https://github.com/lcodes-dev/sesamemail.app/blob/main/docs/self-hosting.md';

const caddy = `    caddy:
        image: caddy:2
        restart: unless-stopped
        command: caddy reverse-proxy --from mail.example.com --to sesame:8000
        ports:
            - '80:80'
            - '443:443'
            - '443:443/udp'
        volumes:
            - caddy:/data`;

function Code({ label, children }: { label: string; children: string }) {
    return (
        <div className="code">
            <div className="code-tabs">
                <span className="on">{label}</span>
                <CopyButton />
            </div>
            <pre>{children}</pre>
        </div>
    );
}

export default function SelfHosting() {
    return (
        <SiteLayout page="selfhosting">
            <article id="sh">
                <span className="sh-label">Open source</span>
                <h1>Self-host Sesame</h1>
                <p className="sh-lead">
                    Run the same app on your own server, with one Docker Compose file. Self-hosted Sesame has no billing
                    and no sign-up page: you create the owner account on first start and invite your team from Settings.
                </p>
                <section id="sh-needs">
                    <h2>You need</h2>
                    <ul>
                        <li>
                            <span className="pip" />
                            An AWS account for Amazon SES. Sesame sends through it, and you pay AWS directly.
                        </li>
                        <li>
                            <span className="pip" />A Linux server with Docker. 1 GB of RAM is enough.
                        </li>
                        <li>
                            <span className="pip" />A domain, such as mail.example.com, served over HTTPS by a reverse
                            proxy: Coolify, Dokploy, nginx, your hosting panel, or Caddy.
                        </li>
                    </ul>
                </section>
                <ol className="steps">
                    <li>
                        <h2>Create compose.yml</h2>
                        <p>
                            On the server, make a folder with a <code>compose.yml</code> file, paste this into it, and
                            change <code>APP_URL</code> to your domain. It must be <code>https</code>, because AWS only
                            sends delivery events to an https address.
                        </p>
                        <Code label="compose.yml">{compose.trimEnd()}</Code>
                    </li>
                    <li>
                        <h2>Start it</h2>
                        <p>
                            Sesame creates its encryption key, migrates the database, and serves the app with its queue
                            worker and scheduler on port 8000. Your data lives in Docker volumes, so it survives
                            restarts and updates.
                        </p>
                        <Code label="Terminal">docker compose up -d</Code>
                    </li>
                    <li>
                        <h2>Point your proxy at it</h2>
                        <p>
                            With a proxy on the same server, send your domain to <code>http://127.0.0.1:8000</code>.
                            With Coolify or Dokploy, remove the two <code>ports</code> lines and set your domain on the{' '}
                            <code>sesame</code> service, with port 8000.
                        </p>
                        <p>
                            No proxy yet? Add Caddy under <code>services:</code>, and <code>caddy: {'{}'}</code> under{' '}
                            <code>volumes:</code>. It gets the HTTPS certificate by itself once your domain points at
                            the server and ports 80 and 443 are open.
                        </p>
                        <Code label="compose.yml">{caddy}</Code>
                    </li>
                    <li>
                        <h2>Create your account</h2>
                        <p>
                            Open your domain right away: until someone has an account, Sesame sends every visitor to its
                            setup page. Create your account, connect AWS with one CloudShell command, and add your
                            sending domain.
                        </p>
                    </li>
                    <li>
                        <h2>Keep it running</h2>
                        <p>Check the install, or update to the latest release:</p>
                        <Code label="Terminal">
                            {'docker compose exec sesame sesame doctor\ndocker compose pull && docker compose up -d'}
                        </Code>
                    </li>
                </ol>
                <p className="sh-more">
                    Preparing AWS, settings, backups and troubleshooting are in the{' '}
                    <a href={guide}>full self-hosting guide</a>.
                </p>
            </article>
        </SiteLayout>
    );
}
