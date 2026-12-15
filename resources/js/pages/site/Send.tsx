import { Link } from '@inertiajs/react';

import DashboardShot from '@/components/site/DashboardShot';
import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Send() {
    return (
        <SiteLayout page="send">
            <section id="ps-hero" className="ps-sec">
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        Sesame Send · transactional email
                    </span>
                    <h1 className="ps-h1">
                        Your app's email, sent from <em>your own SES.</em>
                    </h1>
                    <p className="ps-sub">
                        Receipts, sign-in links and password resets, sent through your Amazon SES account. Verify your
                        domains, keep templates in one place and see every delivery, bounce and open.
                    </p>
                    <div className="ps-ctas">
                        <Link href="/register" className="btn honey lg">
                            Start free trial <HeroIcon name="arrow-right" variant="mini" />
                        </Link>{' '}
                        <Link href="/pricing" className="btn ghost lg">
                            See pricing
                        </Link>
                    </div>
                    <div className="hero-note">
                        <b style={{ color: 'var(--ink)' }}>Send, $5/month</b> · plus about $0.10 per 1,000 emails, paid
                        to AWS
                    </div>
                </div>
            </section>
            <section id="ps-shot" className="ps-sec">
                <div className="wrap">
                    <div className="shot-stage">
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-honey)',
                                    width: '150px',
                                    height: '196px',
                                    left: '50px',
                                    top: '10px',
                                    rotate: '-24deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-blue)',
                                    width: '120px',
                                    height: '156px',
                                    right: '40px',
                                    top: '30px',
                                    rotate: '18deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
                                    width: '110px',
                                    height: '144px',
                                    left: '40px',
                                    bottom: '60px',
                                    rotate: '22deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-teal)',
                                    width: '140px',
                                    height: '182px',
                                    right: '60px',
                                    bottom: '30px',
                                    rotate: '-16deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-lilac)',
                                    width: '56px',
                                    height: '72px',
                                    left: '560px',
                                    top: '8px',
                                    rotate: '14deg',
                                } as React.CSSProperties
                            }
                        />
                        <div className="browser">
                            <div className="browser-bar">
                                <span className="dot" />
                                <span className="dot" />
                                <span className="dot" />
                                <span className="browser-url">
                                    <HeroIcon name="lock-closed" variant="micro" />
                                    sesamemail.app
                                </span>
                                <span style={{ width: '49px' }} />
                            </div>
                            <DashboardShot />
                        </div>
                        <div className="callout" style={{ left: '0', top: '150px', rotate: '-3deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                <HeroIcon name="bell-alert" variant="outline" />
                            </span>
                            <div>
                                <b>What needs you, in one list</b>
                                <span className="t">
                                    Missing DNS records, sandbox regions, unanswered conversations.
                                </span>
                            </div>
                        </div>
                        <div className="callout" style={{ right: '0', top: '300px', rotate: '2.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                <HeroIcon name="shield-check" variant="outline" />
                            </span>
                            <div>
                                <b>Rates against AWS's limits</b>
                                <span className="t">
                                    Bounce and complaint rates, next to the limits SES holds you to.
                                </span>
                            </div>
                        </div>
                        <div className="callout" style={{ left: '110px', bottom: '0', rotate: '-1.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                <HeroIcon name="globe-alt" variant="outline" />
                            </span>
                            <div>
                                <b>Every region at a glance</b>
                                <span className="t">
                                    What each SES region sent today, and how close it is to its quota.
                                </span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="domains" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-teal)',
                            width: '90px',
                            height: '118px',
                            left: '40px',
                            top: '30px',
                            rotate: '-22deg',
                            opacity: '.7',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap split">
                    <div>
                        <span className="kicker">
                            <span className="pip" />
                            Domains and addresses
                        </span>
                        <h2 className="sec-title">Verified before your first send.</h2>
                        <p className="sec-lead">
                            Add a domain and Sesame shows you the DNS records to publish, then checks them and tells you
                            what's still missing.
                        </p>
                        <ul className="sticks">
                            <li>DKIM, SPF and DMARC records, ready to copy</li>
                            <li>Verification status for each record</li>
                            <li>Sending addresses on every verified domain</li>
                            <li>Existing SES identities are never modified; import them instead</li>
                        </ul>
                    </div>
                    <div className="big-art" id="dns-art" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                        <span className="soft" />
                        <span className="soft two" />{' '}
                        <span className="pc-badge">
                            <HeroIcon name="globe-alt" variant="outline" />
                        </span>
                        <div className="crop" inert id="dns-card">
                            <div className="crop-h">
                                fiorelli.it<span className="cbadge ok">Verified</span>
                            </div>
                            <div className="crow">
                                <span className="tg">CNAME</span>
                                <span className="mono">k7x2._domainkey.fiorelli.it</span>
                                <span className="cbadge ok">Found</span>
                            </div>
                            <div className="crow">
                                <span className="tg">CNAME</span>
                                <span className="mono">p4m9._domainkey.fiorelli.it</span>
                                <span className="cbadge ok">Found</span>
                            </div>
                            <div className="crow">
                                <span className="tg">MX</span>
                                <span className="mono">mail.fiorelli.it</span>
                                <span className="cbadge ok">Found</span>
                            </div>
                            <div className="crow">
                                <span className="tg">TXT</span>
                                <span className="mono">mail.fiorelli.it "v=spf1 include:amazonses.com ~all"</span>
                                <span className="cbadge ok">Found</span>
                            </div>
                            <div className="crow">
                                <span className="tg">TXT</span>
                                <span className="mono">_dmarc.fiorelli.it "v=DMARC1; p=none"</span>
                                <span className="cbadge">Checking</span>
                            </div>
                            <div className="caddr">
                                <span>hello@fiorelli.it</span>
                                <span>orders@fiorelli.it</span>
                                <span>no-reply@fiorelli.it</span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="templates-events" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-peach)',
                            width: '80px',
                            height: '104px',
                            right: '50px',
                            top: '10px',
                            rotate: '18deg',
                            opacity: '.7',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Templates and events
                        </span>
                        <h2 className="sec-title">Write it once. See what happened to it.</h2>
                    </div>
                    <div className="pcards two">
                        <article
                            className="pcard"
                            id="card-templates"
                            style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="crop-h">
                                        Templates<small>New template</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="document-text" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>Order confirmed</b>
                                            <span>Your Fiorelli order #4821 is confirmed</span>
                                        </span>
                                        <span className="when">14:32</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="document-text" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>Order shipped</b>
                                            <span>Your order is on its way</span>
                                        </span>
                                        <span className="when">Yesterday</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="document-text" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>Sign-in link</b>
                                            <span>Your sign-in link for Fiorelli</span>
                                        </span>
                                        <span className="when">3 Dec</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="document-text" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>Password reset</b>
                                            <span>Reset your Fiorelli password</span>
                                        </span>
                                        <span className="when">28 Nov</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="document-duplicate" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Templates</span>
                                </div>
                                <p className="pc-line">Write it once, send it from anywhere.</p>
                                <ul className="pc-list">
                                    <li>Receipts, sign-in links and resets kept as templates in Sesame</li>
                                    <li>The copy lives in one place instead of across your codebase</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-events"
                            style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Events
                                        <span className="cchips">
                                            <span className="on">All</span>
                                            <span>Delivered</span>
                                            <span>Bounced</span>
                                            <span>Opened</span>
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:26</span>
                                        <span className="ev" style={{ '--d': '#6b8fc4' } as React.CSSProperties}>
                                            Opened
                                        </span>
                                        <span className="ad">maria.rossi@example.com</span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:24</span>
                                        <span className="ev">Delivered</span>
                                        <span className="ad">maria.rossi@example.com</span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:21</span>
                                        <span className="ev">Delivered</span>
                                        <span className="ad">j.becker@rueckwerk.de</span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:18</span>
                                        <span className="ev" style={{ '--d': '#a8433a' } as React.CSSProperties}>
                                            Bounced
                                        </span>
                                        <span className="ad">info@old-domain.example</span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">14:52</span>
                                        <span className="ev" style={{ '--d': '#dc9a12' } as React.CSSProperties}>
                                            Complained
                                        </span>
                                        <span className="ad">t.wright@example.com</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="queue-list" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Events log</span>
                                </div>
                                <p className="pc-line">Every message, and what happened to it.</p>
                                <ul className="pc-list">
                                    <li>Delivered, bounced, complained and opened, as they happen</li>
                                    <li>Filter by state and find the one a customer is asking about</li>
                                </ul>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="safeguards" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-honey)',
                            width: '100px',
                            height: '130px',
                            left: '30px',
                            top: '120px',
                            rotate: '-18deg',
                            opacity: '.7',
                        } as React.CSSProperties
                    }
                />{' '}
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-rose)',
                            width: '56px',
                            height: '72px',
                            right: '90px',
                            bottom: '60px',
                            rotate: '22deg',
                            opacity: '.7',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Deliverability
                        </span>
                        <h2 className="sec-title" style={{ maxWidth: '900px' }}>
                            Protect the reputation you're building.
                        </h2>
                        <p className="sec-lead">
                            Your domains and sending reputation stay yours. Sesame helps you keep them healthy.
                        </p>
                    </div>
                    <div className="pcards two">
                        <article
                            className="pcard"
                            id="card-suppressions"
                            style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="crop-h">
                                        Suppressions<small>4 addresses</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ad">info@old-domain.example</span>
                                        <span className="cbadge bad">Bounced</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ad">t.wright@example.com</span>
                                        <span className="cbadge">Complained</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ad">orders@closedshop.example</span>
                                        <span className="cbadge bad">Bounced</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ad">a.moreau@example.fr</span>
                                        <span className="cbadge bad">Bounced</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="no-symbol" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Suppressions</span>
                                </div>
                                <p className="pc-line">Stop sending to addresses that bounced or complained.</p>
                                <ul className="pc-list">
                                    <li>Bounces and complaints go on your suppression list</li>
                                    <li>So you don't keep sending to them</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-guards"
                            style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Deliverability<small>fiorelli.it</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="arrow-trending-up" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>Warm-up</b>
                                            <span>New sending starts gently</span>
                                        </span>
                                        <span className="cbadge ok">On</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="check-badge" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>DMARC check</b>
                                            <span>_dmarc.fiorelli.it</span>
                                        </span>
                                        <span className="cbadge ok">Found</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ic">
                                            <HeroIcon name="exclamation-triangle" variant="outline" />
                                        </span>
                                        <span className="cv">
                                            <b>SES block handling</b>
                                            <span>Sending in eu-west-1</span>
                                        </span>
                                        <span className="cbadge ok">Active</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="shield-check" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Safeguards</span>
                                </div>
                                <p className="pc-line">Built in from the first send, with nothing to switch on.</p>
                                <ul className="pc-list">
                                    <li>Warm-up while your reputation builds</li>
                                    <li>A DMARC check that flags a missing record</li>
                                    <li>
                                        SES block handling: if SES pauses your sending, Sesame tells you what to do next
                                    </li>
                                </ul>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="ps-dev" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-lilac)',
                            width: '420px',
                            height: '560px',
                            left: '-140px',
                            top: '60px',
                            rotate: '22deg',
                            opacity: '.55',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap">
                    <div className="dev-stage">
                        <div className="code" id="curl-snippet">
                            <div className="code-tabs">
                                <span className="on">curl</span>
                                <span className="copy">
                                    <HeroIcon name="clipboard-document" variant="micro" />
                                    Copy
                                </span>
                            </div>
                            <pre>
                                <span className="y">{'curl'}</span>
                                {' -X POST https://sesamemail.app/v1/send \\\n  -H '}
                                <span className="s">
                                    {
                                        '"Authorization: Bearer ssm_live_\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022"'
                                    }
                                </span>
                                {' \\\n  -H '}
                                <span className="s">{'"Content-Type: application/json"'}</span>
                                {' \\\n  -d '}
                                <span className="s">
                                    {
                                        '\'{\n    "from": "Fiorelli <hello@fiorelli.it>",\n    "to": "maria.rossi@example.com",\n    "subject": "Your order is on its way",\n    "html": "<p>Thanks, Maria!</p>"\n  }\''
                                    }
                                </span>
                            </pre>
                            <div className="code-res">
                                <span className="st">202 Accepted</span>
                                <br />
                                {'{'} <span className="k">"id"</span>: <span className="s">"…"</span>,{' '}
                                <span className="k">"state"</span>: <span className="s">"…"</span> {'}'}
                            </div>
                        </div>
                        <div className="mcp-stk">
                            <div className="mcp-head">
                                <span className="tile" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        stroke="currentColor"
                                        strokeWidth="1.8"
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                    >
                                        <path d="M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 4l-3 16" />
                                    </svg>
                                </span>
                                <div>
                                    <b>Sesame for Claude and Codex</b>
                                    <span className="t">An MCP server, with OAuth sign-in.</span>
                                </div>
                            </div>
                            <div className="mcp-cmd">
                                <span className="y">claude</span> mcp add --transport http sesame
                                https://sesamemail.app/mcp
                            </div>
                        </div>
                    </div>
                    <div id="dev-copy">
                        <span className="kicker">
                            <span className="pip" />
                            For developers
                        </span>
                        <h2 className="sec-title">Send, contacts and lists, over a plain REST API.</h2>
                        <p className="sec-lead">
                            Every endpoint takes a Bearer API key, <code>ssm_live_…</code>. <code>POST /v1/send</code>{' '}
                            answers <code>202</code> with the message's id and state.
                        </p>
                        <div className="endpoints" id="api-endpoints">
                            <div className="ep-group">
                                <div className="ep-head" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                    <span className="pip" />
                                    Send
                                </div>
                                <div className="ep">
                                    <span className="m post">POST</span>
                                    <code>/v1/send</code>
                                    <span className="d">Send an email</span>
                                </div>
                            </div>
                            <div className="ep-group">
                                <div className="ep-head" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                    <span className="pip" />
                                    Contacts, keyed by email<small>Marketing add-on</small>
                                </div>
                                <div className="ep">
                                    <span className="m put">PUT</span>
                                    <code>
                                        /v1/contacts/{'{'}email{'}'}
                                    </code>
                                    <span className="d">Create or update</span>
                                </div>
                                <div className="ep">
                                    <span className="m get">GET</span>
                                    <code>
                                        /v1/contacts/{'{'}email{'}'}
                                    </code>
                                    <span className="d">Get a contact</span>
                                </div>
                                <div className="ep">
                                    <span className="m get">GET</span>
                                    <code>/v1/contacts</code>
                                    <span className="d">List, with cursor pagination</span>
                                </div>
                                <div className="ep">
                                    <span className="m del">DELETE</span>
                                    <code>
                                        /v1/contacts/{'{'}email{'}'}
                                    </code>
                                    <span className="d">Erase, for GDPR requests</span>
                                </div>
                            </div>
                            <div className="ep-group">
                                <div className="ep-head" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                    <span className="pip" />
                                    Lists<small>Marketing add-on</small>
                                </div>
                                <div className="ep">
                                    <span className="m get">GET</span>
                                    <code>/v1/lists</code>
                                    <span className="d">List all</span>
                                </div>
                                <div className="ep">
                                    <span className="m post">POST</span>
                                    <code>/v1/lists</code>
                                    <span className="d">Create a list</span>
                                </div>
                                <div className="ep">
                                    <span className="m get">GET</span>
                                    <code>
                                        /v1/lists/{'{'}id{'}'}
                                    </code>
                                    <span className="d">Get a list</span>
                                </div>
                                <div className="ep">
                                    <span className="m patch">PATCH</span>
                                    <code>
                                        /v1/lists/{'{'}id{'}'}
                                    </code>
                                    <span className="d">Update a list</span>
                                </div>
                                <div className="ep">
                                    <span className="m del">DELETE</span>
                                    <code>
                                        /v1/lists/{'{'}id{'}'}
                                    </code>
                                    <span className="d">Delete a list</span>
                                </div>
                            </div>
                        </div>
                        <div className="regions-row" id="regions-box">
                            <span className="tile" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                <HeroIcon name="globe-europe-africa" variant="outline" />
                            </span>
                            <div>
                                <b>Multi-region</b>
                                <span className="t">Send from several SES regions in one workspace.</span>
                            </div>
                            <span className="rg">
                                <span>eu-west-1</span>
                                <span>us-east-1</span>
                            </span>
                        </div>
                        <p className="dev-foot">Built on Laravel for Go. Self-hosting is also possible.</p>
                    </div>
                    <div className="put-row" id="put-contact-example">
                        <div>
                            <h3>Sync a user's preferences from your app</h3>
                            <p>
                                <code>
                                    PUT /v1/contacts/{'{'}email{'}'}
                                </code>{' '}
                                is an idempotent upsert: send it whenever a user changes their settings, and the same
                                contact is created or updated.
                            </p>
                        </div>
                        <div className="code">
                            <div className="code-tabs">
                                <span className="on">curl</span>
                                <span className="copy">
                                    <HeroIcon name="clipboard-document" variant="micro" />
                                    Copy
                                </span>
                            </div>
                            <pre>
                                <span className="y">{'curl'}</span>
                                {' -X PUT https://sesamemail.app/v1/contacts/maria.rossi@example.com \\\n  -H '}
                                <span className="s">
                                    {
                                        '"Authorization: Bearer ssm_live_\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022"'
                                    }
                                </span>
                                {' \\\n  -H '}
                                <span className="s">{'"Content-Type: application/json"'}</span>
                                {' \\\n  -d '}
                                <span className="s">
                                    {'\'{"name": "Maria Rossi", "lists": {"lst_product_news": "subscribed"}}\''}
                                </span>
                            </pre>
                        </div>
                    </div>
                </div>
            </section>
            <section id="ps-cta" className="ps-sec">
                <div className="wrap">
                    <div className="cta-stage" id="cta-seed-stage">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-blue)',
                                    width: '140px',
                                    height: '186px',
                                    left: '120px',
                                    top: '40px',
                                    rotate: '-24deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
                                    width: '90px',
                                    height: '120px',
                                    left: '190px',
                                    bottom: '30px',
                                    rotate: '18deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-teal)',
                                    width: '160px',
                                    height: '212px',
                                    right: '110px',
                                    bottom: '20px',
                                    rotate: '22deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-lilac)',
                                    width: '70px',
                                    height: '94px',
                                    right: '200px',
                                    top: '50px',
                                    rotate: '-18deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span className="cta-seed">
                            <i />
                        </span>
                        <div className="cta-in">
                            <h2>Send your first email today.</h2>
                            <p>Send is $5/month. AWS bills your sending directly. No card needed to start.</p>
                            <div className="ps-ctas">
                                <Link href="/register" className="btn ink lg">
                                    Start free trial <HeroIcon name="arrow-right" variant="mini" />
                                </Link>{' '}
                                <Link href="/pricing" className="btn ghost lg">
                                    See pricing
                                </Link>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </SiteLayout>
    );
}
