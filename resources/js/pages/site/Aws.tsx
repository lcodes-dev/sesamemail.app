import { Link } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Aws() {
    return (
        <SiteLayout page="aws">
            <section id="ps-hero" className="ps-sec">
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        Bring your own AWS · How it works
                    </span>
                    <h1 className="ps-h1">
                        Sesame runs on <em>your own SES.</em>
                    </h1>
                    <p className="ps-sub">
                        Every email you send and receive with Sesame goes through the Amazon SES account you already
                        have. Connect it in one click, and keep your domains, your reputation and AWS's own price.
                    </p>
                    <div className="ps-ctas">
                        <Link href="/register" className="btn honey lg">
                            Start free trial <HeroIcon name="arrow-right" variant="mini" />
                        </Link>{' '}
                        <a className="btn ghost lg" href="/docs/api">
                            Read the docs
                        </a>
                    </div>
                    <div className="flow-stage" id="hero-flow">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-lilac)',
                                    width: '64px',
                                    height: '84px',
                                    left: '-36px',
                                    top: '0',
                                    rotate: '-20deg',
                                    opacity: '.8',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-teal)',
                                    width: '88px',
                                    height: '116px',
                                    right: '-48px',
                                    bottom: '-30px',
                                    rotate: '22deg',
                                    opacity: '.8',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
                                    width: '34px',
                                    height: '44px',
                                    left: '47%',
                                    bottom: '-36px',
                                    rotate: '16deg',
                                    opacity: '.8',
                                } as React.CSSProperties
                            }
                        />
                        <div className="flow">
                            <div className="node" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                <span className="seed-b">
                                    <HeroIcon name="code-bracket" variant="outline" />
                                </span>{' '}
                                <b className="nt">Your app and team</b>
                                <small className="ns">API, templates, campaigns, inbox</small>
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crow">
                                        <span className="tm">POST</span>
                                        <span className="ad" style={{ fontFamily: 'var(--mono)', fontSize: '11.5px' }}>
                                            /v1/send
                                        </span>
                                        <span className="cbadge ok" style={{ marginLeft: 'auto' }}>
                                            202
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Spring launch campaign</b>
                                        </span>
                                        <span className="cbadge">Draft</span>
                                    </div>
                                </div>
                            </div>
                            <div className="link">
                                <span>
                                    <HeroIcon name="arrow-right" variant="micro" />
                                </span>
                            </div>
                            <div className="node" style={{ '--c': 'var(--honey)' } as React.CSSProperties}>
                                <span className="seed-b">
                                    <span
                                        className="pip logo-seed"
                                        style={{ width: '18px', height: '25px', rotate: '12deg', margin: '0' }}
                                    >
                                        <i />
                                    </span>
                                </span>{' '}
                                <b className="nt">Sesame</b>
                                <small className="ns">Flat plan fee</small>
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crow">
                                        <span className="tm">15:07</span>
                                        <span className="ev">Delivered</span>
                                        <span className="ad">maria.rossi@fiorelli.it</span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Support · #4</b>
                                        </span>
                                        <span className="cbadge">Open</span>
                                    </div>
                                </div>
                            </div>
                            <div className="link">
                                <span>
                                    <HeroIcon name="arrow-right" variant="micro" />
                                </span>
                            </div>
                            <div className="node aws" style={{ '--c': 'var(--surf)' } as React.CSSProperties}>
                                <span className="yours">Your account</span>{' '}
                                <span className="seed-b">
                                    <HeroIcon name="cloud" variant="outline" />
                                </span>{' '}
                                <b className="nt">Your Amazon SES</b>
                                <small className="ns">Billed by AWS, ~$0.10 / 1,000</small>
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crow">
                                        <span className="cv">
                                            <b>fiorelli.it</b>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Your reputation</b>
                                        </span>
                                        <span className="cbadge ok">Yours</span>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="why" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Why your own AWS
                        </span>
                        <h2 className="sec-title">Your email shouldn't live in someone else's account.</h2>
                        <p className="sec-lead">
                            Sesame is the app on top. The sending, the domains and the bill for it stay with you.
                        </p>
                    </div>
                    <div className="pcards">
                        <article
                            className="pcard"
                            id="why-domains"
                            style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Addresses<small>Add domain</small>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>fiorelli.it</b>
                                            <span>Domain · DKIM and DMARC</span>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>hello@fiorelli.it</b>
                                            <span>Sending address</span>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>support@fiorelli.it</b>
                                            <span>Inbox address</span>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="shield-check" variant="outline" />
                                </span>
                                <h3 className="pc-name">Your domains and reputation stay yours</h3>
                                <p className="pc-desc">
                                    Your verified domains and your sending reputation live in your own SES account. If
                                    you ever leave Sesame, they stay right where they are.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="why-price"
                            style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true" style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        This month<small>Two bills</small>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Amazon SES</b>
                                            <span>Billed by AWS</span>
                                        </span>
                                        <span className="amt">
                                            ~$0.10<small>/ 1,000</small>
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Sesame · Send plan</b>
                                            <span>Flat fee</span>
                                        </span>
                                        <span className="amt">
                                            $5<small>/ mo</small>
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <span>Per-email fee from Sesame</span>
                                        </span>
                                        <span className="amt">$0</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="banknotes" variant="outline" />
                                </span>
                                <h3 className="pc-name">You pay AWS's own price for sending</h3>
                                <p className="pc-desc">
                                    AWS bills you for sending directly. Sesame charges one flat plan fee, with nothing
                                    added per email, so sending more only grows the AWS part.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="why-direct"
                            style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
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
                                    <HeroIcon name="arrows-right-left" variant="outline" />
                                </span>
                                <h3 className="pc-name">Nothing sits between you and SES</h3>
                                <p className="pc-desc">
                                    Sesame sends and receives through your own SES account, so there's no middle layer
                                    reselling it to you. What you see in Sesame is what SES did.
                                </p>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="connect" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            Connect in one click
                        </span>
                        <h2 className="sec-title" style={{ maxWidth: '900px' }}>
                            One stack in AWS, and you're connected.
                        </h2>
                        <p className="sec-lead">
                            Sesame gives you a CloudFormation quick-create stack. You launch it from your own AWS
                            console, and it sets up everything Sesame needs.
                        </p>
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
                        <div className="pstep" id="step-launch">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-teal)', '--r': '-14deg' } as React.CSSProperties}
                            >
                                <span>1</span>
                            </div>
                            <h3>Launch stack in AWS</h3>
                            <p>
                                From Sesame's settings, open the quick-create stack in your AWS console, signed in as
                                you already are.
                            </p>
                            <div className="demo">
                                <span className="mini-btn" style={{ rotate: '-2deg' }}>
                                    <HeroIcon name="bolt" variant="micro" />
                                    Launch stack in AWS
                                </span>
                                <span className="mini-alt">Opens the AWS console in a new tab</span>
                            </div>
                        </div>
                        <div className="pstep" id="step-role">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-blue)', '--r': '10deg' } as React.CSSProperties}
                            >
                                <span>2</span>
                            </div>
                            <h3>AWS creates a role for Sesame</h3>
                            <p>
                                Create the stack and AWS makes a role Sesame can use. It lives in your account, and you
                                can remove it any time.
                            </p>
                            <div className="demo">
                                <div className="dns-row" style={{ rotate: '1.5deg' }}>
                                    <HeroIcon name="identification" variant="micro" />
                                    Role for Sesame
                                    <span className="ok">
                                        <HeroIcon
                                            name="check"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px' }}
                                        />
                                        Created
                                    </span>
                                </div>
                            </div>
                        </div>
                        <div className="pstep" id="step-verify">
                            <div
                                className="pnum"
                                style={{ '--c': 'var(--p-rose)', '--r': '-8deg' } as React.CSSProperties}
                            >
                                <span>3</span>
                            </div>
                            <h3>Sesame verifies it</h3>
                            <p>
                                Back in Sesame, it checks the role works and your account is connected. Then add a
                                domain and send.
                            </p>
                            <div className="demo">
                                <div className="dns-row" style={{ rotate: '-1deg' }}>
                                    <HeroIcon name="cloud" variant="micro" />
                                    Amazon SES
                                    <span className="ok">
                                        <HeroIcon
                                            name="check"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px' }}
                                        />
                                        Connected
                                    </span>
                                </div>
                            </div>
                        </div>
                    </div>
                    <div className="alt" id="connect-alt">
                        <div>
                            <span className="tile" style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}>
                                <HeroIcon name="key" variant="outline" />
                            </span>
                            <h3>Rather do it by hand?</h3>
                            <p>Paste a Role ARN or a pair of access keys instead. Same result, no stack.</p>
                        </div>
                        <div className="crop" inert aria-hidden="true">
                            <div className="crop-h">
                                Role ARN<small>Option A</small>
                            </div>
                            <div className="cfield">arn:aws:iam::…</div>
                            <div className="pad" />
                        </div>
                        <div className="crop" inert aria-hidden="true">
                            <div className="crop-h">
                                Access keys<small>Option B</small>
                            </div>
                            <div className="cfield">Access key ID</div>
                            <div className="cfield">Secret access key</div>
                            <div className="pad" />
                        </div>
                    </div>
                </div>
            </section>
            <section id="role" className="ps-sec">
                <div className="wrap">
                    <div className="role-band">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--honey)',
                                    width: '220px',
                                    height: '292px',
                                    left: '-90px',
                                    bottom: '-110px',
                                    rotate: '-24deg',
                                    opacity: '.7',
                                } as React.CSSProperties
                            }
                        />{' '}
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-peach)',
                                    width: '90px',
                                    height: '120px',
                                    left: '380px',
                                    top: '-40px',
                                    rotate: '26deg',
                                    opacity: '.7',
                                } as React.CSSProperties
                            }
                        />
                        <div>
                            <span className="kicker">
                                <span className="pip" />
                                Permissions
                            </span>
                            <h2 className="sec-title">Exactly what the role can do.</h2>
                            <p className="sec-lead">
                                The role the stack creates covers sending, receiving and tracking your email. Here's all
                                of it, in plain words.
                            </p>
                        </div>
                        <div className="perm-card" id="role-card">
                            <div className="perm-head">
                                Role for Sesame<span className="tag">In your AWS account</span>
                            </div>
                            <div className="perm">
                                <span className="ps" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                    <HeroIcon name="paper-airplane" variant="outline" />
                                </span>
                                <div>
                                    <b>Send email through SES</b>
                                    <span className="t">Transactional email and campaigns, from your own account.</span>
                                </div>
                                <span className="yes">
                                    <HeroIcon name="check" variant="micro" />
                                </span>
                            </div>
                            <div className="perm">
                                <span className="ps" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                    <HeroIcon name="globe-alt" variant="outline" />
                                </span>
                                <div>
                                    <b>Create and verify your domains and addresses</b>
                                    <span className="t">
                                        It never changes identities you already have, unless you import them.
                                    </span>
                                </div>
                                <span className="yes">
                                    <HeroIcon name="check" variant="micro" />
                                </span>
                            </div>
                            <div className="perm">
                                <span className="ps" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                    <HeroIcon name="signal" variant="outline" />
                                </span>
                                <div>
                                    <b>Set up event tracking</b>
                                    <span className="t">
                                        SES configuration sets, plus an SNS topic and SQS queue named{' '}
                                        <code>sesame-*</code>.
                                    </span>
                                </div>
                                <span className="yes">
                                    <HeroIcon name="check" variant="micro" />
                                </span>
                            </div>
                            <div className="perm">
                                <span className="ps" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                    <HeroIcon name="no-symbol" variant="outline" />
                                </span>
                                <div>
                                    <b>Manage your SES suppression list</b>
                                    <span className="t">So bounced and complained addresses aren't sent to again.</span>
                                </div>
                                <span className="yes">
                                    <HeroIcon name="check" variant="micro" />
                                </span>
                            </div>
                            <div className="perm">
                                <span className="ps" style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}>
                                    <HeroIcon name="inbox-arrow-down" variant="outline" />
                                </span>
                                <div>
                                    <b>Set up receiving for inboxes</b>
                                    <span className="t">
                                        SES receipt rules and a private S3 bucket for incoming mail.
                                    </span>
                                </div>
                                <span className="yes">
                                    <HeroIcon name="check" variant="micro" />
                                </span>
                            </div>
                            <div className="never">
                                <span className="tile" style={{ '--c': 'var(--honey)' } as React.CSSProperties}>
                                    <HeroIcon name="lock-closed" variant="outline" />
                                </span>
                                <div>
                                    <b>Nothing else in your account.</b>
                                    <span className="t">Delete the stack anytime to revoke access.</span>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="regions-self" className="ps-sec">
                <div className="wrap">
                    <div className="two-up">
                        <article
                            className="pcard"
                            id="regions-card"
                            style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Fiorelli workspace · Regions<small>Add region</small>
                                    </div>
                                    <div className="crow">
                                        <span
                                            className="rp"
                                            style={{ '--d': 'var(--p-blue)' } as React.CSSProperties}
                                        />
                                        <b>Europe (Ireland)</b>
                                        <span className="m">eu-west-1</span>
                                        <span className="r">fiorelli.it</span>
                                    </div>
                                    <div className="crow">
                                        <span
                                            className="rp"
                                            style={{ '--d': 'var(--p-rose)' } as React.CSSProperties}
                                        />
                                        <b>Europe (Frankfurt)</b>
                                        <span className="m">eu-central-1</span>
                                        <span className="r">mail.fiorelli.de</span>
                                    </div>
                                    <div className="crow">
                                        <span
                                            className="rp"
                                            style={{ '--d': 'var(--p-green)' } as React.CSSProperties}
                                        />
                                        <b>US East (N. Virginia)</b>
                                        <span className="m">us-east-1</span>
                                        <span className="r">fiorelli.com</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="globe-alt" variant="outline" />
                                </span>
                                <h3 className="pc-name">Several SES regions, one workspace.</h3>
                                <p className="pc-desc">
                                    Use the SES regions you already send from, side by side in the same workspace.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="self-hosting-card"
                            style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div
                                    className="crop"
                                    inert
                                    aria-hidden="true"
                                    style={{ width: '300px', rotate: '2deg' }}
                                >
                                    <div className="crop-h">
                                        Sesame<small>Self-hosted</small>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b>Your own servers</b>
                                            <span>Run by your team</span>
                                        </span>
                                        <span className="cbadge ok">Running</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="server-stack" variant="outline" />
                                </span>
                                <h3 className="pc-name">Prefer to run it yourself?</h3>
                                <p className="pc-desc">
                                    For teams that want Sesame on their own servers, self-hosting is an option too. Same
                                    app, on your own infrastructure.
                                </p>
                                <a className="btn ghost pc-cta" href="https://github.com/lcodes-dev/sesamemail.app">
                                    Self-hosting docs <HeroIcon name="arrow-right" variant="mini" />
                                </a>
                            </div>
                        </article>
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
                            <h2>Bring your AWS. We'll bring the rest.</h2>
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
