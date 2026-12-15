import { Link } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Marketing() {
    return (
        <SiteLayout page="marketing">
            <section id="hero">
                <div className="wrap">
                    <span className="eyebrow">
                        <span className="pip" />
                        Sesame Marketing
                    </span>
                    <h1 className="hero-title">
                        Campaigns, sent from <em>your own SES.</em>
                    </h1>
                    <p className="hero-sub">
                        Write a campaign, pick a list, send. Your audience, signup forms and unsubscribe pages live next
                        to your app's email, on the domains you already verified.
                    </p>
                    <div className="hero-ctas">
                        <Link href="/register" className="btn honey lg">
                            Start free trial <HeroIcon name="arrow-right" variant="mini" />
                        </Link>{' '}
                        <Link href="/pricing" className="btn ghost lg">
                            See pricing
                        </Link>
                    </div>
                    <div className="hero-note">
                        <HeroIcon name="tag" variant="mini" />
                        <span>
                            <b>Marketing, +$20/month</b> on Send, or in Engage
                        </span>
                    </div>
                </div>
            </section>
            <section id="shot-sec" className="ps-sec">
                <div className="wrap" id="app-shot">
                    <div className="shot-stage">
                        <span
                            className="mseed"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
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
                                    '--c': 'var(--p-green)',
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
                                    '--c': 'var(--p-blue)',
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
                                    '--c': 'var(--p-lilac)',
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
                                    '--c': 'var(--p-honey)',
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
                            <div className="shot-view" inert id="shot-view">
                                <aside className="a-side" id="a-side">
                                    <div className="a-logo">
                                        <span className="pip logo-seed">
                                            <i />
                                        </span>
                                        sesame
                                    </div>
                                    <div className="a-ws">
                                        <span className="av">AW</span>
                                        <div>
                                            <b>Admin Workspace</b>
                                            <small>Own AWS · eu-central-1</small>
                                        </div>
                                        <HeroIcon name="chevron-up-down" variant="micro" />
                                    </div>
                                    <div className="a-search">
                                        Search or do…<kbd>⌘K</kbd>
                                    </div>
                                    <div className="a-nav" style={{ marginTop: '12px' }}>
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="home" variant="outline" />
                                            </span>
                                            Overview
                                        </span>
                                    </div>
                                    <div className="a-group">Email</div>
                                    <div className="a-nav">
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="globe-alt" variant="outline" />
                                            </span>
                                            Addresses
                                        </span>{' '}
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="inbox-arrow-down" variant="outline" />
                                            </span>
                                            Inbox<span className="cnt">3</span>
                                        </span>{' '}
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="document-text" variant="outline" />
                                            </span>
                                            Templates
                                        </span>{' '}
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="signal" variant="outline" />
                                            </span>
                                            Events
                                        </span>
                                    </div>
                                    <div className="a-group">Marketing</div>
                                    <div className="a-nav">
                                        <span className="on">
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="megaphone" variant="outline" />
                                            </span>
                                            Campaigns
                                        </span>{' '}
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="users" variant="outline" />
                                            </span>
                                            Audience
                                        </span>
                                    </div>
                                    <div className="a-group">Workspace</div>
                                    <div className="a-nav">
                                        <span>
                                            <span
                                                className="t"
                                                style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}
                                            >
                                                <HeroIcon name="code-bracket" variant="outline" />
                                            </span>
                                            Developers
                                        </span>{' '}
                                        <span>
                                            <span className="t" style={{ '--c': '#e4d6c6' } as React.CSSProperties}>
                                                <HeroIcon name="cog-6-tooth" variant="outline" />
                                            </span>
                                            Settings
                                        </span>
                                    </div>
                                    <div className="a-me">
                                        <span className="ini">SM</span>Sofia Marchetti
                                    </div>
                                </aside>
                                <main className="a-main" id="a-main">
                                    <div className="a-head">
                                        <div>
                                            <h3>Campaigns</h3>
                                            <p>Sending from news@sesame.dev · through SES in eu-central-1</p>
                                        </div>
                                        <div className="acts">
                                            <span className="a-btn">
                                                <HeroIcon name="arrow-up-tray" variant="micro" />
                                                Import CSV
                                            </span>
                                            <span className="a-btn honey">
                                                <HeroIcon name="plus" variant="micro" />
                                                New campaign
                                            </span>
                                        </div>
                                    </div>
                                    <div className="a-stats">
                                        <div className="a-stat">
                                            <span>
                                                Subscribers <em style={{ fontStyle: 'normal' }}>all lists</em>
                                            </span>
                                            <b>7,739</b>
                                            <small>+212 in the last 30 days</small>
                                        </div>
                                        <div className="a-stat">
                                            <span>
                                                Sent <em style={{ fontStyle: 'normal' }}>30 days</em>
                                            </span>
                                            <b>18,420</b>
                                            <small>4 campaigns</small>
                                        </div>
                                        <div className="a-stat">
                                            <span>
                                                Opened <em style={{ fontStyle: 'normal' }}>30 days</em>
                                            </span>
                                            <b>41.6%</b>
                                            <small>7,663 of 18,420</small>
                                        </div>
                                        <div className="a-stat">
                                            <span>
                                                Unsubscribed <em style={{ fontStyle: 'normal' }}>30 days</em>
                                            </span>
                                            <b>0.3%</b>
                                            <small>55 people</small>
                                        </div>
                                    </div>
                                    <div className="a-cols">
                                        <div className="a-card" id="a-campaigns">
                                            <div className="a-card-h">
                                                All campaigns<span>Drafts (2)</span>
                                            </div>
                                            <div className="a-row th">
                                                <span>Campaign</span>
                                                <span>Status</span>
                                                <span className="n">Recipients</span>
                                                <span className="n">Opened</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>December product update</b>
                                                    <small>Newsletter · started 15 Dec, 10:00</small>
                                                    <div className="a-prog">
                                                        <i style={{ width: '64%' }} />
                                                    </div>
                                                </div>
                                                <span>
                                                    <span className="badge amber">Sending</span>
                                                </span>
                                                <span className="n">4,812</span>
                                                <span className="n">–</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>Holiday support hours</b>
                                                    <small>2 lists · draft, edited 11:42</small>
                                                </div>
                                                <span>
                                                    <span className="badge gray">Draft</span>
                                                </span>
                                                <span className="n">6,940</span>
                                                <span className="n">–</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>Multi-region is here</b>
                                                    <small>Product updates · 2 Dec, 14:30</small>
                                                </div>
                                                <span>
                                                    <span className="badge green">Sent</span>
                                                </span>
                                                <span className="n">2,309</span>
                                                <span className="n">48.2%</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>November product update</b>
                                                    <small>Newsletter · 18 Nov, 10:00</small>
                                                </div>
                                                <span>
                                                    <span className="badge green">Sent</span>
                                                </span>
                                                <span className="n">4,701</span>
                                                <span className="n">40.9%</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>Beta invite, wave 3</b>
                                                    <small>Beta waitlist · 12 Nov, 16:15</small>
                                                </div>
                                                <span>
                                                    <span className="badge green">Sent</span>
                                                </span>
                                                <span className="n">612</span>
                                                <span className="n">62.4%</span>
                                            </div>
                                            <div className="a-row">
                                                <div>
                                                    <b>Welcome to the beta</b>
                                                    <small>Beta waitlist · draft, edited 15:07</small>
                                                </div>
                                                <span>
                                                    <span className="badge gray">Draft</span>
                                                </span>
                                                <span className="n">618</span>
                                                <span className="n">–</span>
                                            </div>
                                        </div>
                                        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
                                            <div className="a-card" id="a-lists">
                                                <div className="a-card-h">
                                                    Lists<span>Audience</span>
                                                </div>
                                                <div className="a-list">
                                                    <span
                                                        className="pip"
                                                        style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                                                    />
                                                    <b>Newsletter</b>
                                                    <span>4,812</span>
                                                </div>
                                                <div className="a-list">
                                                    <span
                                                        className="pip"
                                                        style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                                                    />
                                                    <b>Product updates</b>
                                                    <span>2,309</span>
                                                </div>
                                                <div className="a-list">
                                                    <span
                                                        className="pip"
                                                        style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                                                    />
                                                    <b>Beta waitlist</b>
                                                    <span>618</span>
                                                </div>
                                            </div>
                                            <div className="a-card" id="a-forms">
                                                <div className="a-card-h">
                                                    Signup forms<span>New form</span>
                                                </div>
                                                <div className="a-list">
                                                    <HeroIcon
                                                        name="document-text"
                                                        variant="micro"
                                                        style={{ width: '15px', height: '15px', color: '#8a7774' }}
                                                    />
                                                    <b>Footer signup</b>
                                                    <span>Newsletter</span>
                                                </div>
                                                <div className="a-list">
                                                    <HeroIcon
                                                        name="document-text"
                                                        variant="micro"
                                                        style={{ width: '15px', height: '15px', color: '#8a7774' }}
                                                    />
                                                    <b>Beta waitlist</b>
                                                    <span>Beta waitlist</span>
                                                </div>
                                            </div>
                                        </div>
                                    </div>
                                </main>
                            </div>
                        </div>
                        <div
                            className="callout"
                            style={{ left: '-10px', top: '420px', width: '280px', rotate: '-3deg' }}
                        >
                            <span className="tile" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                <HeroIcon name="megaphone" variant="outline" />
                            </span>
                            <div>
                                <b>All your campaigns</b>
                                <span className="t">Sending, drafts, and how each one did.</span>
                            </div>
                        </div>
                        <div className="callout" style={{ right: '0', top: '560px', rotate: '2.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                <HeroIcon name="users" variant="outline" />
                            </span>
                            <div>
                                <b>Lists next to campaigns</b>
                                <span className="t">Your audience lists and signup forms, a click away.</span>
                            </div>
                        </div>
                        <div className="callout" style={{ left: '110px', bottom: '0', rotate: '-1.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                <HeroIcon name="paper-airplane" variant="outline" />
                            </span>
                            <div>
                                <b>Sent through your SES</b>
                                <span className="t">From news@sesame.dev, in the region you picked.</span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="features" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-green)',
                            width: '64px',
                            height: '84px',
                            left: '70px',
                            top: '120px',
                            rotate: '-20deg',
                        } as React.CSSProperties
                    }
                />{' '}
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-blue)',
                            width: '44px',
                            height: '58px',
                            right: '96px',
                            top: '200px',
                            rotate: '18deg',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            What Marketing adds
                        </span>
                        <h2 className="sec-title">Newsletters and announcements, without a second email tool.</h2>
                        <p className="sec-lead">
                            Marketing sits next to Send in the same workspace: same AWS account, same domains, same
                            events and suppressions.
                        </p>
                    </div>
                    <div className="feat" id="feat-ses" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                        <div className="feat-text">
                            <span className="pc-badge">
                                <HeroIcon name="paper-airplane" variant="outline" />
                            </span>
                            <h3>Campaigns sent through your own SES.</h3>
                            <p>
                                Every campaign goes out from your Amazon SES account, in the region you choose. AWS
                                bills you for sending directly, and Sesame is one flat fee on top.
                            </p>
                            <ul className="ticks">
                                <li>Pick the SES region each workspace sends from</li>
                                <li>SES is about $0.10 per 1,000 emails, paid to AWS</li>
                                <li>Delivered, bounced, complained and opened, in one events log</li>
                            </ul>
                        </div>
                        <div className="feat-art" id="vis-ses">
                            <span className="soft" />
                            <span className="soft two" />
                            <div className="flow">
                                <div className="m-card node">
                                    <span className="tile" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                        <HeroIcon name="megaphone" variant="outline" />
                                    </span>
                                    <div>
                                        <b>December product update</b>
                                        <small>Newsletter · 4,812 recipients</small>
                                    </div>
                                    <span className="r">
                                        <span className="badge amber">Sending</span>
                                    </span>
                                </div>
                                <span className="flow-arrow" />
                                <div className="m-card node">
                                    <span className="tile" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                        <HeroIcon name="cloud" variant="outline" />
                                    </span>
                                    <div>
                                        <b>Your Amazon SES</b>
                                        <small>Your AWS account · eu-central-1</small>
                                    </div>
                                    <span className="r">
                                        <span className="badge green">Production</span>
                                    </span>
                                </div>
                                <span className="flow-arrow" />
                                <div className="m-card node">
                                    <span className="tile" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                        <HeroIcon name="users" variant="outline" />
                                    </span>
                                    <div>
                                        <b>Your subscribers</b>
                                        <small>From news@sesame.dev</small>
                                    </div>
                                    <span className="r mono" style={{ color: 'var(--muted)' }}>
                                        3,081 / 4,812
                                    </span>
                                </div>
                                <span className="cost">
                                    <HeroIcon name="receipt-percent" variant="micro" />
                                    Sending billed by AWS, about $0.10 per 1,000
                                </span>
                            </div>
                        </div>
                    </div>
                    <div
                        className="feat flip"
                        id="feat-audience"
                        style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                    >
                        <div className="feat-text">
                            <span className="pc-badge">
                                <HeroIcon name="users" variant="outline" />
                            </span>
                            <h3>Audience lists, with CSV import.</h3>
                            <p>
                                Keep a list per newsletter or announcement. Bring your existing subscribers over with a
                                CSV and map its columns once.
                            </p>
                            <ul className="ticks">
                                <li>A list for each newsletter or kind of announcement</li>
                                <li>Import from CSV into any list</li>
                                <li>Suppressed addresses are skipped, so old bounces stay out</li>
                            </ul>
                        </div>
                        <div className="feat-art" id="vis-audience">
                            <span className="soft" />
                            <span className="soft two" />
                            <div className="m-card">
                                <div className="m-h">
                                    Import to Newsletter<span className="badge blue">Step 2 of 2</span>
                                </div>
                                <div className="file">
                                    <HeroIcon name="document-arrow-up" variant="mini" />
                                    <b>subscribers-export.csv</b>
                                    <small>1,204 rows</small>
                                </div>
                                <div className="map">
                                    <div className="map-row">
                                        <span className="col">email_address</span>
                                        <HeroIcon name="arrow-right" variant="micro" />
                                        <span className="to">
                                            Email
                                            <HeroIcon name="chevron-down" variant="micro" />
                                        </span>
                                    </div>
                                    <div className="map-row">
                                        <span className="col">first_name</span>
                                        <HeroIcon name="arrow-right" variant="micro" />
                                        <span className="to">
                                            First name
                                            <HeroIcon name="chevron-down" variant="micro" />
                                        </span>
                                    </div>
                                    <div className="map-row">
                                        <span className="col">signup_date</span>
                                        <HeroIcon name="arrow-right" variant="micro" />
                                        <span className="to" style={{ color: 'var(--muted)', fontWeight: '500' }}>
                                            Don't import
                                            <HeroIcon name="chevron-down" variant="micro" />
                                        </span>
                                    </div>
                                </div>
                                <div className="sum">
                                    <div>
                                        <b>1,186</b>
                                        <small>to add</small>
                                    </div>
                                    <div>
                                        <b>12</b>
                                        <small>already on the list</small>
                                    </div>
                                    <div>
                                        <b>6</b>
                                        <small>suppressed, skipped</small>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </div>
                    <div className="pcards" id="feat-grid">
                        <article
                            className="pcard"
                            id="feat-forms"
                            style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="crop-h">
                                        Signup form<small>Public link</small>
                                    </div>
                                    <div
                                        style={{
                                            padding: '11px 12px 0',
                                            fontFamily: 'var(--disp)',
                                            fontWeight: '700',
                                            fontSize: '15px',
                                        }}
                                    >
                                        Get the Sesame newsletter
                                    </div>
                                    <div className="cfield">maria.rossi@fiorelli.it</div>
                                    <div className="cfoot">
                                        <span className="cbtn pri">Subscribe</span>
                                        <span style={{ fontSize: '11px', color: 'var(--muted)' }}>
                                            Unsubscribe any time
                                        </span>
                                    </div>
                                    <div className="crow" style={{ borderTop: '1px solid var(--line)' }}>
                                        <span className="cv">
                                            <b>Footer signup</b>
                                            <span>Adds to Newsletter</span>
                                        </span>
                                        <span className="cbadge ok">+1 today</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="pencil-square" variant="outline" />
                                </span>
                                <span className="pc-name">Public signup forms</span>
                                <p className="pc-line">
                                    Make a form for a list and share it. People who sign up land straight in that list,
                                    ready for your next campaign.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="feat-prefs"
                            style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Email preferences<small>maria.rossi@fiorelli.it</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ccb on">
                                            <HeroIcon name="check" variant="micro" />
                                        </span>
                                        <span className="cv">
                                            <b>Newsletter</b>
                                            <span>Once a month</span>
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="ccb on">
                                            <HeroIcon name="check" variant="micro" />
                                        </span>
                                        <span className="cv">
                                            <b>Product updates</b>
                                            <span>When something ships</span>
                                        </span>
                                    </div>
                                    <div className="crow">
                                        <span className="ccb" />
                                        <span className="cv">
                                            <b>Beta waitlist</b>
                                            <span>Invites to try new things</span>
                                        </span>
                                    </div>
                                    <div className="cfoot">
                                        <span className="cbtn pri">Save</span>
                                        <span style={{ fontSize: '11.5px', fontWeight: '600', color: '#94600a' }}>
                                            Unsubscribe from everything
                                        </span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="adjustments-horizontal" variant="outline" />
                                </span>
                                <span className="pc-name">Unsubscribe and preference pages</span>
                                <p className="pc-line">
                                    Every campaign links to a page where people choose which lists they stay on, or
                                    leave them all in one click.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="feat-safeguards"
                            style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert>
                                    <div className="crop-h">
                                        Warm-up<small>news.sesame.dev</small>
                                    </div>
                                    <div className="warm-bars" style={{ height: '56px', margin: '12px 12px 10px' }}>
                                        <i style={{ height: '10%' }} />
                                        <i style={{ height: '16%' }} />
                                        <i style={{ height: '24%' }} />
                                        <i style={{ height: '34%' }} />
                                        <i style={{ height: '46%' }} />
                                        <i style={{ height: '60%' }} />
                                        <i className="later" style={{ height: '76%' }} />
                                        <i className="later" style={{ height: '90%' }} />
                                        <i className="later" style={{ height: '100%' }} />
                                    </div>
                                    <div className="crow" style={{ borderTop: '1px solid var(--line)' }}>
                                        <span className="cv">
                                            <b
                                                style={{
                                                    fontFamily: 'var(--mono)',
                                                    fontWeight: '500',
                                                    fontSize: '11.5px',
                                                }}
                                            >
                                                info@old-domain.example
                                            </b>
                                            <span>Bounced · skipped by campaigns</span>
                                        </span>
                                        <span className="cbadge">Suppressed</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="shield-check" variant="outline" />
                                </span>
                                <span className="pc-name">Deliverability safeguards</span>
                                <p className="pc-line">
                                    New domains warm up gradually, and bounced or complained addresses go on your
                                    suppression list, so campaigns skip them.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="feat-domains"
                            style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Addresses<small>Add address</small>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b
                                                style={{
                                                    fontFamily: 'var(--mono)',
                                                    fontWeight: '500',
                                                    fontSize: '12px',
                                                }}
                                            >
                                                sesame.dev
                                            </b>
                                            <span>DKIM, SPF and DMARC found</span>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="crow">
                                        <span className="cv">
                                            <b
                                                style={{
                                                    fontFamily: 'var(--mono)',
                                                    fontWeight: '500',
                                                    fontSize: '12px',
                                                }}
                                            >
                                                news.sesame.dev
                                            </b>
                                            <span>DKIM, SPF and DMARC found</span>
                                        </span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="cfoot" style={{ fontSize: '11px', color: 'var(--muted)' }}>
                                        Used by<span className="cbadge mute">Send</span>
                                        <span className="cbadge mute">Marketing</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="globe-alt" variant="outline" />
                                </span>
                                <span className="pc-name">The same verified domains as Send</span>
                                <p className="pc-line">
                                    No second DNS setup. Campaigns go out from the domains and addresses you already
                                    verified for your app's email.
                                </p>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="api-sync" className="ps-sec">
                <div className="wrap">
                    <div className="put-row">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'rgb(255 252 248 / .55)',
                                    width: '90px',
                                    height: '118px',
                                    left: '-26px',
                                    bottom: '-40px',
                                    rotate: '22deg',
                                } as React.CSSProperties
                            }
                        />
                        <div style={{ position: 'relative' }}>
                            <span className="kicker">
                                <span className="pip" />
                                For developers
                            </span>
                            <h3>Sync contacts and lists from your app.</h3>
                            <p>
                                Keep your audience in step with your own user data over the API, with the same Bearer
                                API key you send with.
                            </p>
                            <ul>
                                <li>
                                    <span className="m-dot" />
                                    <code>
                                        PUT /v1/contacts/{'{'}email{'}'}
                                    </code>{' '}
                                    creates or updates a contact
                                </li>
                                <li>
                                    <span className="m-dot" />
                                    <code>/v1/lists</code> to create and manage lists
                                </li>
                            </ul>
                            <span className="incl">
                                <HeroIcon name="check-circle" variant="micro" />
                                Included with the Marketing add-on
                            </span>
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
                                {' -X PUT \\\n  https://sesamemail.app/v1/contacts/maria.rossi@example.com \\\n  -H '}
                                <span className="s">
                                    {
                                        '"Authorization: Bearer ssm_live_\u2022\u2022\u2022\u2022\u2022\u2022\u2022\u2022"'
                                    }
                                </span>
                                {' \\\n  -H '}
                                <span className="s">{'"Content-Type: application/json"'}</span>
                                {' \\\n  -d '}
                                <span className="s">
                                    {'\'{"name": "Maria Rossi",\n       "lists": {"lst_product_news": "subscribed"}}\''}
                                </span>
                            </pre>
                        </div>
                    </div>
                </div>
            </section>
            <section id="final-cta" className="ps-sec">
                <div className="wrap">
                    <div className="cta-stage" id="cta-seed-stage">
                        <span
                            className="blob"
                            style={
                                {
                                    '--c': 'var(--p-rose)',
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
                                    '--c': 'var(--p-green)',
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
                                    '--c': 'var(--p-lilac)',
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
                                    '--c': 'var(--p-blue)',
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
                            <h2>Your next campaign, from your own SES.</h2>
                            <p>
                                Everything unlocked for 7 days, Marketing included.
                                <br />
                                No card needed to start.
                            </p>
                            <div className="hero-ctas">
                                <Link href="/register" className="btn ink lg">
                                    Start free trial <HeroIcon name="arrow-right" variant="mini" />
                                </Link>{' '}
                                <Link href="/pricing" className="btn ghost lg">
                                    See pricing
                                </Link>
                            </div>
                            <div className="cta-prices">
                                <span>
                                    <b>Marketing</b> +$20/mo on Send
                                </span>
                                <span>
                                    <b>Engage</b> $30/mo, all three
                                </span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </SiteLayout>
    );
}
