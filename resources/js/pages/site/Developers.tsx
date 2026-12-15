import { Link } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Developers() {
    return (
        <SiteLayout page="developers">
            <section id="ps-hero" className="ps-sec">
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        Sesame for developers
                    </span>
                    <h1 className="ps-h1">
                        A REST API for <em>your own SES.</em>
                    </h1>
                    <p className="ps-sub">
                        Send email, sync contacts and manage lists from your app with a Bearer API key. Everything that
                        happens next shows up in Events.
                    </p>
                    <div className="ps-ctas">
                        <Link href="/register" className="btn honey lg">
                            Start free trial <HeroIcon name="arrow-right" variant="mini" />
                        </Link>{' '}
                        <a className="btn ghost lg" href="/docs/api">
                            Read the API docs
                        </a>
                    </div>
                    <div className="hero-note">
                        <HeroIcon name="check-circle" variant="mini" />
                        7-day free trial, no card needed
                    </div>
                    <div className="dv-send" id="send-example">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-honey)',
                                    width: '150px',
                                    height: '200px',
                                    left: '0',
                                    top: '260px',
                                    rotate: '-22deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-teal)',
                                    width: '110px',
                                    height: '146px',
                                    right: '10px',
                                    top: '20px',
                                    rotate: '18deg',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
                                    width: '56px',
                                    height: '74px',
                                    left: '560px',
                                    bottom: '6px',
                                    rotate: '24deg',
                                } as React.CSSProperties
                            }
                        />
                        <div className="code" style={{ textAlign: 'left' }}>
                            <div className="code-tabs">
                                <span className="on">curl</span>
                                <span className="meth">POST /v1/send</span>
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
                                        '"Authorization: Bearer ssm_live_\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022"'
                                    }
                                </span>
                                {' \\\n  -H '}
                                <span className="s">{'"Content-Type: application/json"'}</span>
                                {' \\\n  -d '}
                                <span className="s">
                                    {
                                        '\'{\n    "from": "Fiorelli <hello@fiorelli.it>",\n    "to": "maria.rossi@example.com",\n    "subject": "Your order is on its way",\n    "html": "<p>Thanks for your order, Maria!</p>"\n  }\''
                                    }
                                </span>
                            </pre>
                        </div>
                        <div className="dv-res" style={{ textAlign: 'left' }}>
                            <div className="dv-res-top">
                                Response<span className="ok">202 Accepted</span>
                            </div>
                            <pre>
                                {'{\n  '}
                                <span className="k">{'"id"'}</span>
                                {': '}
                                <span className="s">{'"9f2c41e8-\u2026"'}</span>
                                {',\n  '}
                                <span className="k">{'"state"'}</span>
                                {': '}
                                <span className="s">{'"queued"'}</span>
                                {'\n}'}
                            </pre>
                            <div className="dv-notes">
                                <div className="dv-note">
                                    <span>
                                        <b>Accepted, not waited on.</b> Sesame queues it and hands it to your SES.
                                    </span>
                                </div>
                                <div className="dv-note">
                                    <span>
                                        <b>Keep the id.</b> Delivered, bounced and opened all land in Events against it.
                                    </span>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="dv-endpoints" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            API reference
                        </span>
                        <h2 className="sec-title">Send, contacts and lists.</h2>
                        <p className="sec-lead">
                            Every endpoint takes a Bearer API key, <code>ssm_live_…</code>. Contacts and lists come with
                            the Marketing add-on.
                        </p>
                    </div>
                    <div className="dv-api">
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
                        <div className="dv-put" id="put-contact-example">
                            <span
                                className="blob"
                                style={
                                    {
                                        '--c': 'rgb(255 252 248 / .55)',
                                        width: '160px',
                                        height: '212px',
                                        right: '-50px',
                                        top: '-60px',
                                        rotate: '-20deg',
                                    } as React.CSSProperties
                                }
                            />
                            <h3>Sync a user's preferences from your app</h3>
                            <p>
                                <code>
                                    PUT /v1/contacts/{'{'}email{'}'}
                                </code>{' '}
                                is an idempotent upsert: send it whenever a user changes their settings, and the same
                                contact is created or updated.
                            </p>
                            <div className="code">
                                <div className="code-tabs">
                                    <span className="on">curl</span>
                                    <span className="meth">
                                        PUT /v1/contacts/{'{'}email{'}'}
                                    </span>
                                    <span className="copy">
                                        <HeroIcon name="clipboard-document" variant="micro" />
                                        Copy
                                    </span>
                                </div>
                                <pre>
                                    <span className="y">{'curl'}</span>
                                    {' -X PUT \\\n  https://sesamemail.app/v1/contacts/maria@example.com \\\n  -H '}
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
                                            '\'{\n    "name": "Maria Rossi",\n    "lists": { "lst_product_news": "subscribed" }\n  }\''
                                        }
                                    </span>
                                </pre>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="dv-keys" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-peach)',
                            width: '120px',
                            height: '160px',
                            right: '-40px',
                            top: '80px',
                            rotate: '22deg',
                            opacity: '.6',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            API keys
                        </span>
                        <h2 className="sec-title">A key per workspace, shown once.</h2>
                        <p className="sec-lead">
                            Create keys in Settings for the workspace you're sending from, and put them in your app's
                            environment.
                        </p>
                    </div>
                    <div className="pcards">
                        <article
                            className="pcard"
                            id="key-workspace"
                            style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="k-crumb">
                                        Fiorelli / Settings / <b>API keys</b>
                                    </div>
                                    <div className="crop-h">
                                        API keys<span className="cbtn pri">+ Create key</span>
                                    </div>
                                    <div className="k-row">
                                        <b>Checkout service</b>
                                        <span className="pre">ssm_live_7Hq2…</span>
                                    </div>
                                    <div className="k-row">
                                        <b>Order notifications</b>
                                        <span className="pre">ssm_live_Bn4w…</span>
                                    </div>
                                    <div className="k-row">
                                        <b>Password resets</b>
                                        <span className="pre">ssm_live_e91K…</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="key" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Per workspace</span>
                                </div>
                                <p className="pc-line">Made in Settings, for the workspace you send from.</p>
                                <p className="pc-text">
                                    Each workspace has its own keys, so production and staging never share one.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="key-once"
                            style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        New API key<small>Checkout service</small>
                                    </div>
                                    <div className="k-new">
                                        <div className="t">
                                            <HeroIcon name="exclamation-triangle" variant="micro" />
                                            Copy your new key now
                                        </div>
                                        <p>You won't be able to see it again after you leave this page.</p>
                                        <div className="k-field">
                                            ssm_live_7Hq2kVx9Lp4mRt8eWb…
                                            <span className="cp">
                                                <HeroIcon name="clipboard-document" variant="micro" />
                                                Copy
                                            </span>
                                        </div>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="eye" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Shown once</span>
                                </div>
                                <p className="pc-line">Copy it when you create it.</p>
                                <p className="pc-text">
                                    After that Sesame only shows its first characters, never the whole key.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="key-prefix"
                            style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="crop-h">
                                        .env<small>your app</small>
                                    </div>
                                    <div className="k-env">
                                        <span className="c"># Sesame Mail</span>
                                        <br />
                                        SESAME_API_KEY=<mark>ssm_live_</mark>7Hq2…
                                        <br />
                                        <span className="c"># Database</span>
                                        <br />
                                        DATABASE_URL=postgres://…
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="tag" variant="outline" />
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Easy to spot</span>
                                </div>
                                <p className="pc-line">Every key starts with the same prefix.</p>
                                <p className="pc-text">
                                    Look for <code>ssm_live_</code> and you can tell a Sesame key apart in your config
                                    at a glance.
                                </p>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="dv-events" className="ps-sec">
                <div className="wrap dv-split">
                    <div
                        className="pc-art ev-stage"
                        id="events-mock"
                        style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                    >
                        <span className="soft" />
                        <span className="soft two" />
                        <div className="crop" inert>
                            <div className="crop-h">
                                Events<small>Fiorelli</small>
                            </div>
                            <div className="ev-chips">
                                <span className="on">All</span>
                                <span>Delivered</span>
                                <span>Bounced</span>
                                <span>Complained</span>
                                <span>Opened</span>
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
                                <span className="ev" style={{ '--d': '#2f8f5b' } as React.CSSProperties}>
                                    Delivered
                                </span>
                                <span className="ad">maria.rossi@example.com</span>
                            </div>
                            <div className="crow">
                                <span className="tm">15:21</span>
                                <span className="ev" style={{ '--d': '#2f8f5b' } as React.CSSProperties}>
                                    Delivered
                                </span>
                                <span className="ad">j.becker@nordwerk.de</span>
                            </div>
                            <div className="crow">
                                <span className="tm">15:18</span>
                                <span className="ev" style={{ '--d': '#dc9a12' } as React.CSSProperties}>
                                    Bounced
                                </span>
                                <span className="ad">info@old-domain.example</span>
                            </div>
                            <div className="crow">
                                <span className="tm">15:09</span>
                                <span className="ev" style={{ '--d': '#2f8f5b' } as React.CSSProperties}>
                                    Delivered
                                </span>
                                <span className="ad">l.moreau@atelier-lune.fr</span>
                            </div>
                            <div className="crow">
                                <span className="tm">14:52</span>
                                <span className="ev" style={{ '--d': '#c0564a' } as React.CSSProperties}>
                                    Complained
                                </span>
                                <span className="ad">t.wright@example.com</span>
                            </div>
                            <div className="crow">
                                <span className="tm">14:47</span>
                                <span className="ev" style={{ '--d': '#6b8fc4' } as React.CSSProperties}>
                                    Opened
                                </span>
                                <span className="ad">a.kowalska@example.com</span>
                            </div>
                        </div>
                    </div>
                    <div>
                        <span className="kicker">
                            <span className="pip" />
                            Events
                        </span>
                        <h2 className="sec-title">Follow every message after the 202.</h2>
                        <p className="sec-lead">
                            The events log picks up where the API leaves off: what happened to each email, as your SES
                            reports it.
                        </p>
                        <div className="ev-types">
                            <div className="ev-type">
                                <span className="sd" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                    <HeroIcon name="check" variant="mini" />
                                </span>
                                <div>
                                    <b>Delivered</b>
                                    <p>It reached the recipient's mail server.</p>
                                </div>
                            </div>
                            <div className="ev-type">
                                <span className="sd" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                    <HeroIcon name="arrow-uturn-left" variant="mini" />
                                </span>
                                <div>
                                    <b>Bounced</b>
                                    <p>It couldn't be delivered to that address.</p>
                                </div>
                            </div>
                            <div className="ev-type">
                                <span className="sd" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                    <HeroIcon name="flag" variant="mini" />
                                </span>
                                <div>
                                    <b>Complained</b>
                                    <p>The recipient marked it as spam.</p>
                                </div>
                            </div>
                            <div className="ev-type">
                                <span className="sd" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                    <HeroIcon name="envelope-open" variant="mini" />
                                </span>
                                <div>
                                    <b>Opened</b>
                                    <p>The recipient opened it.</p>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="dv-mcp" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-lilac)',
                            width: '90px',
                            height: '120px',
                            left: '-50px',
                            top: '560px',
                            rotate: '-20deg',
                            opacity: '.6',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap dv-split">
                    <div>
                        <span className="kicker">
                            <span className="pip" />
                            MCP server
                        </span>
                        <h2 className="sec-title">Let Claude and Codex use Sesame.</h2>
                        <p className="sec-lead">
                            Sesame runs an MCP server, so your coding agent can send email and look things up in your
                            workspace for you.
                        </p>
                        <div className="mcp-steps">
                            <div className="mcp-step">
                                <span className="n" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                    1
                                </span>
                                <div>
                                    <b>Add the server</b>
                                    <span className="t">One line in your terminal for Claude Code.</span>
                                    <div className="mcp-cmd">
                                        <span className="y">claude</span> mcp add --transport http sesame
                                        https://sesamemail.app/mcp
                                    </div>
                                </div>
                            </div>
                            <div className="mcp-step">
                                <span className="n" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                    2
                                </span>
                                <div>
                                    <b>Sign in with OAuth</b>
                                    <span className="t">
                                        Approve it in the browser with your Sesame account. No API key to paste.
                                    </span>
                                </div>
                            </div>
                            <div className="mcp-step">
                                <span className="n" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                    3
                                </span>
                                <div>
                                    <b>Ask</b>
                                    <span className="t">In plain words, from wherever you're already working.</span>
                                </div>
                            </div>
                        </div>
                    </div>
                    <div
                        className="pc-art mcp-stage"
                        id="mcp-chat"
                        style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}
                    >
                        <span className="soft" />
                        <span className="soft two" />
                        <div className="dv-chat">
                            <div className="dv-chat-top">
                                <HeroIcon name="command-line" variant="micro" />
                                Claude Code<span className="conn">sesame connected</span>
                            </div>
                            <div className="dv-chat-body">
                                <div className="msg-you">Send the welcome template to test@fiorelli.it</div>
                                <div className="msg-ai">
                                    <span className="tool">
                                        <HeroIcon name="wrench" variant="micro" />
                                        sesame · send
                                    </span>
                                    <br />
                                    Sent “Welcome to Fiorelli” to test@fiorelli.it from hello@fiorelli.it. It's queued.
                                </div>
                                <div className="msg-you">What bounced yesterday?</div>
                                <div className="msg-ai">
                                    <span className="tool">
                                        <HeroIcon name="wrench" variant="micro" />
                                        sesame · events
                                    </span>
                                    <br />
                                    Three emails bounced yesterday:{' '}
                                    <div className="b-list">
                                        <div>
                                            <span className="t">09:14</span>info@old-domain.example
                                            <span className="r">Invoice for November</span>
                                        </div>
                                        <div>
                                            <span className="t">11:02</span>m.conti@example.com
                                            <span className="r">Reset your password</span>
                                        </div>
                                        <div>
                                            <span className="t">17:45</span>sales@closed-shop.example
                                            <span className="r">Order on its way</span>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="dv-docs" className="ps-sec">
                <div className="wrap">
                    <a className="docs-card" id="docs-card" href="/docs/api">
                        <div className="pc-art" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                            <span className="soft" />
                            <span className="soft two" />
                            <div className="crop" inert>
                                <div className="crop-h">
                                    API docs<small>sesamemail.app</small>
                                </div>
                                <div className="crow on">
                                    <span className="pip" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties} />
                                    Send
                                </div>
                                <div className="crow">
                                    <span className="pip" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties} />
                                    Contacts
                                </div>
                                <div className="crow">
                                    <span className="pip" style={{ '--c': 'var(--p-green)' } as React.CSSProperties} />
                                    Lists
                                </div>
                                <div className="crow">
                                    <span className="pip" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties} />
                                    MCP server
                                </div>
                            </div>
                        </div>
                        <div className="docs-in">
                            <span className="pc-badge" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                <HeroIcon name="book-open" variant="outline" />
                            </span>
                            <div>
                                <h3>Read the API docs</h3>
                                <p>
                                    Every endpoint with its fields and responses, API keys and the MCP server, in one
                                    place.
                                </p>
                            </div>
                            <span className="go">
                                <HeroIcon name="arrow-right" variant="mini" />
                            </span>
                        </div>
                    </a>
                    <p className="built">
                        <span className="pip" />
                        Built on <b>Laravel for Go</b>. Self-hosting is also possible.
                    </p>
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
                            <h2>Your first 202 is minutes away.</h2>
                            <p>Everything unlocked for 7 days. No card needed to start.</p>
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
