import { Link } from '@inertiajs/react';

import { CopyButton } from '@/components/site/CopyButton';
import CtaSection from '@/components/site/CtaSection';
import DashboardShot from '@/components/site/DashboardShot';
import { GitHubMark, githubUrl } from '@/components/site/GitHub';
import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Home() {
    return (
        <SiteLayout page="home">
            <section id="ps-hero" className="ps-sec">
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        <span className="os-tag">Open source</span>
                        <span className="dot" />
                        <span>
                            Email on your own <span className="os-amazon">Amazon </span>SES
                        </span>
                    </span>
                    <h1 className="ps-h1">
                        Open-source email, on <em>your own AWS.</em>
                    </h1>
                    <p className="ps-sub">
                        Transactional email, a shared inbox and marketing campaigns, sent through your Amazon SES
                        account. We run it for a flat fee, or you run it yourself, free.
                    </p>
                    <div className="ps-ctas">
                        <Link href="/register" className="btn honey lg">
                            Start free trial <HeroIcon name="arrow-right" variant="mini" />
                        </Link>{' '}
                        <Link href="/self-hosting" className="btn ink lg self-host">
                            <GitHubMark />
                            Self-host it
                        </Link>
                    </div>
                    <div className="hero-notes">
                        <div className="hero-note">
                            <HeroIcon name="check-circle" variant="mini" />
                            Cloud: 7-day free trial, no card needed
                        </div>
                        <div className="hero-note">
                            <HeroIcon name="check-circle" variant="mini" />
                            Self-hosted: free, everything unlocked
                        </div>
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
            <section id="ps-products" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Three products, one app
                        </span>
                        <h2 className="sec-title">Send it, answer it, grow it.</h2>
                        <p className="sec-lead">
                            Start with Send for your app's email. Add Inbox and Marketing when you need them, all in the
                            same workspace.
                        </p>
                    </div>
                    <div className="pcards">
                        <article
                            className="pcard"
                            id="card-send"
                            style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Latest events<small>All events</small>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:26</span>
                                        <span className="ev">Delivered</span>
                                        <span className="ad">maria.rossi@fiorelli.it</span>
                                    </div>
                                    <div className="crow">
                                        <span className="tm">15:21</span>
                                        <span className="ev">Delivered</span>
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
                                        <span className="tm">15:12</span>
                                        <span className="ev" style={{ '--d': '#6b8fc4' } as React.CSSProperties}>
                                            Opened
                                        </span>
                                        <span className="ad">sofia.marchetti@example.com</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        stroke="currentColor"
                                        strokeWidth="1.8"
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                    >
                                        <path d="M21 3 10.5 13.5" />
                                        <path d="M21 3l-6.5 18-4-7.5L3 9.5z" />
                                    </svg>
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Send</span>
                                    <span className="pc-price">$5/mo</span>
                                </div>
                                <p className="pc-line">Transactional email from your app, through your own SES.</p>
                                <ul className="pc-list">
                                    <li>Domains and addresses, with DNS setup and verification</li>
                                    <li>Templates</li>
                                    <li>Events log: delivered, bounced, complained, opened</li>
                                    <li>Suppressions, warm-up, DMARC check and SES block handling</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-inbox"
                            style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true" style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Support<small>Go to inbox</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">HK</span>
                                        <span className="cv">
                                            <b>Hannah Kessler</b>
                                            <span>#12 · Invoice shows the wrong VAT number</span>
                                        </span>
                                        <span className="cbadge">no reply 4 h</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">OH</span>
                                        <span className="cv">
                                            <b>Omar Haddad</b>
                                            <span>#11 · Can't verify our domain</span>
                                        </span>
                                        <span className="cbadge">no reply 2 h</span>
                                    </div>
                                    <div className="cfoot">
                                        <span className="cbtn pri">Assign to me</span>
                                        <span className="cbtn">Reply</span>
                                        <span className="cbtn">Close</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        stroke="currentColor"
                                        strokeWidth="1.8"
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                    >
                                        <path d="M3 14h5l2 3h4l2-3h5v6H3z" />
                                        <path d="M12 3v9M8.5 8.5 12 12l3.5-3.5" />
                                    </svg>
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Inbox</span>
                                    <span className="pc-price">+$10/mo</span>
                                </div>
                                <p className="pc-line">Receive on your domain and answer as a team.</p>
                                <ul className="pc-list">
                                    <li>Shared support inbox on your own addresses</li>
                                    <li>Assign conversations and track their status</li>
                                    <li>Saved replies</li>
                                    <li>A closing email when a conversation is done</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-marketing"
                            style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Signup form<small>Public link</small>
                                    </div>
                                    <div
                                        style={{
                                            padding: '10px 11px 0',
                                            fontFamily: 'var(--disp)',
                                            fontWeight: '700',
                                            fontSize: '14px',
                                        }}
                                    >
                                        Get the Fiorelli newsletter
                                    </div>
                                    <div className="cfield">you@company.com</div>
                                    <div className="cfoot">
                                        <span className="cbtn pri">Subscribe</span>
                                        <span style={{ fontSize: '10.5px', color: 'var(--muted)' }}>
                                            Unsubscribe anytime
                                        </span>
                                    </div>
                                    <div className="crow" style={{ borderTop: '1px solid var(--line)' }}>
                                        <span className="cv">
                                            <b>Customers</b>
                                            <span>Audience list · imported from CSV</span>
                                        </span>
                                        <span className="cbadge ok">List</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        stroke="currentColor"
                                        strokeWidth="1.8"
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                    >
                                        <path d="M4 10v4l12 5V5L4 10z" />
                                        <path d="M16 9a3 3 0 0 1 0 6M7 14.5 8.5 20" />
                                    </svg>
                                </span>
                                <div className="pc-top">
                                    <span className="pc-name">Marketing</span>
                                    <span className="pc-price">+$20/mo</span>
                                </div>
                                <p className="pc-line">Campaigns to your audience, from the same domains.</p>
                                <ul className="pc-list">
                                    <li>Campaigns</li>
                                    <li>Audience lists, with CSV import</li>
                                    <li>Public signup forms</li>
                                    <li>Unsubscribe and preference pages</li>
                                </ul>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="ps-aws" className="ps-sec">
                <div className="wrap">
                    <div className="aws-band">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--honey)',
                                    width: '300px',
                                    height: '400px',
                                    left: '-110px',
                                    top: '-90px',
                                    rotate: '-24deg',
                                    opacity: '.7',
                                    zIndex: '0',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-peach)',
                                    width: '220px',
                                    height: '296px',
                                    right: '-70px',
                                    top: '220px',
                                    rotate: '30deg',
                                    opacity: '.7',
                                    zIndex: '0',
                                } as React.CSSProperties
                            }
                        />
                        <div className="ps-center">
                            <span className="kicker">
                                <span className="pip" />
                                Bring your own AWS
                            </span>
                            <h2 className="sec-title">Your AWS, your reputation, your bill.</h2>
                            <p className="sec-lead" style={{ color: '#5b4317' }}>
                                Sesame sends through your own Amazon SES account. Your domains and sending reputation
                                stay yours, and nothing sits between you and AWS's price. And Sesame is open source, so
                                it can run on your servers as well.
                            </p>
                        </div>
                        <div className="receipts" id="cost-receipts">
                            <div className="receipt" style={{ rotate: '-4deg' }}>
                                <div className="bill-head">
                                    Amazon Web Services · SES<span className="tag">Billed by AWS</span>
                                </div>
                                <div className="bill-amt">AWS rates</div>
                                <div className="bill-note">
                                    What sending costs on Amazon SES, charged per email and paid to AWS directly.
                                </div>
                            </div>
                            <span className="plus-seed">
                                <HeroIcon
                                    name="plus"
                                    variant="solid"
                                    style={{ width: '30px', height: '30px', rotate: '12deg' }}
                                />
                            </span>
                            <div className="receipt sesame" style={{ rotate: '3deg' }}>
                                <div className="bill-head">
                                    Sesame Mail · Send plan<span className="tag">Flat fee</span>
                                </div>
                                <div className="bill-amt">
                                    $5<small>per month</small>
                                </div>
                                <div className="bill-note">
                                    The same whether you send a hundred emails or a million.
                                </div>
                            </div>
                        </div>
                        <p className="aws-versus">
                            <b>No per-email pricing from Sesame.</b> Services that charge per email cost more with every
                            message you send; here, only the AWS part grows.
                        </p>
                        <div className="aws-stickers">
                            <div className="aws-stk">
                                <span className="tile" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                    <HeroIcon name="bolt" variant="outline" />
                                </span>
                                <b>Connect in one click</b>
                                <span className="t">
                                    A CloudFormation quick-create stack sets it up. Or paste a Role ARN or access keys.
                                </span>
                            </div>
                            <div className="aws-stk">
                                <span className="tile" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                    <HeroIcon name="shield-check" variant="outline" />
                                </span>
                                <b>Your setup stays as it is</b>
                                <span className="t">
                                    Existing SES identities are never modified. Import them when you're ready.
                                </span>
                            </div>
                            <div className="aws-stk">
                                <span className="tile" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                    <HeroIcon name="globe-alt" variant="outline" />
                                </span>
                                <b>Any region you use</b>
                                <span className="t">Send from several SES regions in one workspace.</span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="ps-how" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            How it works
                        </span>
                        <h2 className="sec-title" style={{ maxWidth: '900px' }}>
                            From AWS account to first email in three steps.
                        </h2>
                    </div>
                    <div className="path">
                        <svg className="trail" viewBox="0 0 1128 200" preserveAspectRatio="none" fill="none">
                            <path
                                d="M110 70 C 260 10, 330 150, 490 130 S 760 30, 860 70"
                                stroke="currentColor"
                                strokeWidth="3"
                                strokeDasharray="2 12"
                                strokeLinecap="round"
                            />
                        </svg>
                        <div className="pstep" id="step-connect">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-teal)', '--r': '-14deg' } as React.CSSProperties}
                            >
                                <span>1</span>
                            </div>
                            <h3>Connect AWS</h3>
                            <p>Launch the quick-create stack in your AWS console and Sesame is connected.</p>
                            <div className="demo">
                                <span className="mini-btn" style={{ rotate: '-2deg' }}>
                                    <HeroIcon name="bolt" variant="micro" />
                                    Launch stack in AWS
                                </span>
                                <span className="mini-alt">or paste a Role ARN / access keys</span>
                            </div>
                        </div>
                        <div className="pstep" id="step-verify">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-blue)', '--r': '10deg' } as React.CSSProperties}
                            >
                                <span>2</span>
                            </div>
                            <h3>Verify a domain</h3>
                            <p>Add the DNS records Sesame shows you. It checks them and tells you what's missing.</p>
                            <div className="demo">
                                <div className="dns-row" style={{ rotate: '1.5deg' }}>
                                    CNAME · dkim1._domainkey
                                    <span className="ok">
                                        <HeroIcon
                                            name="check"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px' }}
                                        />
                                        Found
                                    </span>
                                </div>
                                <div className="dns-row" style={{ rotate: '-1deg' }}>
                                    TXT · _dmarc
                                    <span className="ok">
                                        <HeroIcon
                                            name="check"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px' }}
                                        />
                                        Found
                                    </span>
                                </div>
                            </div>
                        </div>
                        <div className="pstep" id="step-send">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-rose)', '--r': '-8deg' } as React.CSSProperties}
                            >
                                <span>3</span>
                            </div>
                            <h3>Send</h3>
                            <p>
                                From your code, a template or a campaign. Every delivery, bounce and open lands in
                                Events.
                            </p>
                            <div className="demo">
                                <div className="code-mini">
                                    <span className="y">POST</span> /v1/send
                                    <br />
                                    <span className="g">202 Accepted</span>
                                </div>
                            </div>
                        </div>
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
                                <CopyButton />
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
                        <p className="dev-foot">
                            Built on Laravel for Go. Open source, with the code on <a href={githubUrl}>GitHub</a>.
                        </p>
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
                                <CopyButton />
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
                    <div id="selfhost-row">
                        <div>
                            <span className="kicker">
                                <span className="pip" />
                                Open source
                            </span>
                            <h3>Run Sesame on your own servers</h3>
                            <p>
                                The whole app is open source. Self-hosted, it has no billing and no plans, so Send,
                                Inbox and Marketing are all unlocked, and it still sends through your own AWS SES
                                account.
                            </p>
                            <div className="acts">
                                <Link className="btn ink" href="/self-hosting">
                                    Read the self-hosting guide <HeroIcon name="arrow-right" variant="mini" />
                                </Link>
                                <a className="btn ghost" href={githubUrl}>
                                    <GitHubMark />
                                    View on GitHub
                                </a>
                            </div>
                        </div>
                        <div className="code">
                            <div className="code-tabs">
                                <span className="on">shell</span>
                                <CopyButton />
                            </div>
                            <pre>
                                <span className="y">mkdir</span>
                                {' sesame && '}
                                <span className="y">cd</span>
                                {' sesame\n'}
                                <span className="y">nano</span>
                                {' compose.yml   '}
                                <span className="c"># paste the file from the guide</span>
                                {'\n'}
                                <span className="y">docker</span>
                                {' compose up -d'}
                            </pre>
                        </div>
                    </div>
                </div>
            </section>
            <section id="ps-pricing" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Pricing
                        </span>
                        <h2 className="sec-title" style={{ maxWidth: '900px' }}>
                            A flat fee. Sending at AWS's price.
                        </h2>
                    </div>
                    <div className="ps-plans">
                        <div className="plan" id="plan-send">
                            <div className="plan-top">
                                <span className="plan-name">Send</span>
                            </div>
                            <div className="plan-for">Transactional email, with add-ons when you need them.</div>
                            <div className="plan-price">
                                <b>$5</b>
                                <span>/ month</span>
                            </div>
                            <div className="plan-yr">or $50 a year</div>
                            <div className="addons">
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                        <svg
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.8"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <path d="M3 14h5l2 3h4l2-3h5v6H3z" />
                                            <path d="M12 3v9M8.5 8.5 12 12l3.5-3.5" />
                                        </svg>
                                    </span>
                                    Inbox<span className="amt">+$10 / month</span>
                                </div>
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                        <svg
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.8"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <path d="M4 10v4l12 5V5L4 10z" />
                                            <path d="M16 9a3 3 0 0 1 0 6M7 14.5 8.5 20" />
                                        </svg>
                                    </span>
                                    Marketing<span className="amt">+$20 / month</span>
                                </div>
                            </div>
                            <Link href="/register" className="btn honey">
                                Start free trial
                            </Link>
                        </div>
                        <div className="plan best" id="plan-engage">
                            <span className="save-seed">
                                <span>
                                    Saves
                                    <br />
                                    $5<small>a month</small>
                                </span>
                            </span>
                            <div className="plan-top">
                                <span className="plan-name">Engage</span>
                            </div>
                            <div className="plan-for">Send, Inbox and Marketing together.</div>
                            <div className="plan-price">
                                <b>$30</b>
                                <span>/ month</span>
                            </div>
                            <div className="plan-yr">or $300 a year</div>
                            <div className="addons">
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--surf)' } as React.CSSProperties}>
                                        <svg
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.8"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <path d="M21 3 10.5 13.5" />
                                            <path d="M21 3l-6.5 18-4-7.5L3 9.5z" />
                                        </svg>
                                    </span>
                                    Send<span className="amt">included</span>
                                </div>
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--surf)' } as React.CSSProperties}>
                                        <svg
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.8"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <path d="M3 14h5l2 3h4l2-3h5v6H3z" />
                                            <path d="M12 3v9M8.5 8.5 12 12l3.5-3.5" />
                                        </svg>
                                    </span>
                                    Inbox<span className="amt">included</span>
                                </div>
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--surf)' } as React.CSSProperties}>
                                        <svg
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.8"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <path d="M4 10v4l12 5V5L4 10z" />
                                            <path d="M16 9a3 3 0 0 1 0 6M7 14.5 8.5 20" />
                                        </svg>
                                    </span>
                                    Marketing<span className="amt">included</span>
                                </div>
                            </div>
                            <Link href="/register" className="btn ink">
                                Start free trial
                            </Link>
                        </div>
                    </div>
                    <div id="plan-selfhost" className="os-strip">
                        <span className="os-seed">
                            <GitHubMark className="" />
                        </span>
                        <div>
                            <h3>
                                Self-hosted <span className="free">Free</span>
                            </h3>
                            <p>
                                Open source, on your own servers. No billing and no plans: Send, Inbox and Marketing are
                                all unlocked. AWS still bills sending, as always.
                            </p>
                        </div>
                        <div className="acts">
                            <Link className="btn ink" href="/self-hosting">
                                Self-host it
                            </Link>
                            <a className="btn ghost" href={githubUrl}>
                                GitHub
                            </a>
                        </div>
                    </div>
                    <div className="note-stks" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                        <span className="chip">7-day free trial, everything unlocked</span>
                        <span className="chip">No card needed to start</span>
                        <span className="chip">Yearly: 2 months free</span>
                        <span className="chip">AWS bills sending separately</span>
                        <span className="chip">Billed by Creem</span>
                        <span className="chip" style={{ background: 'var(--honey)', borderColor: '#f0c440' }}>
                            <Link href="/pricing">See full pricing →</Link>
                        </span>
                    </div>
                </div>
            </section>
            <section id="ps-faq" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            FAQ
                        </span>
                        <h2 className="sec-title">Good questions.</h2>
                    </div>
                    <div className="qa-grid">
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Do I need my own AWS account?</b>
                                <p>
                                    Yes. Sesame only runs on your own Amazon SES account, so sending, reputation and the
                                    AWS bill are all yours.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>How do I connect AWS?</b>
                                <p>
                                    In one click, with a CloudFormation quick-create stack. You can also paste a Role
                                    ARN or access keys.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>What will sending cost me?</b>
                                <p>
                                    AWS bills you for SES sending directly, at AWS's own rates. Sesame is a flat plan
                                    fee on top, from $5 a month, with nothing charged per email.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Will Sesame change my existing SES setup?</b>
                                <p>
                                    No. Existing SES identities are never modified. You can import them into Sesame
                                    instead.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>What happens after the 7-day trial?</b>
                                <p>
                                    The trial has everything unlocked and needs no card to start. Pick a plan to keep
                                    going.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Can my team work in it too?</b>
                                <p>Yes. Invite teammates as Owner or Member.</p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Who handles billing?</b>
                                <p>
                                    Creem, as merchant of record, bills your Sesame plan. AWS bills sending separately.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Can I self-host Sesame?</b>
                                <p>
                                    Yes. Sesame is open source, with the code on <a href={githubUrl}>GitHub</a>.
                                    Self-hosted, there's no billing and no plans, so everything is unlocked, and it
                                    still sends through your own AWS SES. The{' '}
                                    <Link href="/self-hosting">self-hosting guide</Link> walks you through it.
                                </p>
                            </div>
                        </div>
                    </div>
                    <p className="faq-more">
                        Anything else? The <Link href="/docs/api">docs</Link> go into detail.
                    </p>
                </div>
            </section>
            <CtaSection
                description="Let us run it, with everything unlocked for 7 days and no card needed. Or run the open-source code yourself, free."
                secondaryHref="/self-hosting"
                secondaryLabel="Self-host it"
                secondaryIcon={<GitHubMark />}
            />
        </SiteLayout>
    );
}
