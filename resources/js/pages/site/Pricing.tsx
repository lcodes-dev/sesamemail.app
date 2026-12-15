import { Link } from '@inertiajs/react';
import { useState } from 'react';

import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Pricing() {
    const [yearly, setYearly] = useState(false);
    const [inbox, setInbox] = useState(true);
    const [marketing, setMarketing] = useState(false);
    // A year costs ten months.
    const price = (monthly: number) => `$${yearly ? monthly * 10 : monthly}`;
    const per = yearly ? '/ year' : '/ month';
    const other = (monthly: number) => (yearly ? `or $${monthly} a month` : `or $${monthly * 10} a year`);

    return (
        <SiteLayout page="pricing">
            <section id="ps-hero" className="ps-sec">
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-blue)',
                            width: '54px',
                            height: '72px',
                            left: '70px',
                            top: '150px',
                            rotate: '-22deg',
                        } as React.CSSProperties
                    }
                />{' '}
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-rose)',
                            width: '30px',
                            height: '40px',
                            left: '230px',
                            top: '300px',
                            rotate: '18deg',
                        } as React.CSSProperties
                    }
                />{' '}
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-teal)',
                            width: '60px',
                            height: '80px',
                            right: '140px',
                            top: '210px',
                            rotate: '24deg',
                        } as React.CSSProperties
                    }
                />{' '}
                <span
                    className="blob"
                    style={
                        {
                            '--c': 'var(--p-lilac)',
                            width: '28px',
                            height: '37px',
                            right: '110px',
                            top: '110px',
                            rotate: '-16deg',
                        } as React.CSSProperties
                    }
                />
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        Pricing
                    </span>
                    <h1 className="ps-h1">
                        One flat fee. Sending at <em>AWS's price.</em>
                    </h1>
                    <p className="ps-sub">
                        Start with Send for your app's email, add Inbox or Marketing when you need them. Sesame never
                        charges per email.
                    </p>
                    <div className="bill-toggle" id="billing-toggle" role="group" aria-label="Billing period">
                        <button
                            type="button"
                            className={yearly ? '' : 'on'}
                            aria-pressed={!yearly}
                            onClick={() => setYearly(false)}
                        >
                            Monthly
                        </button>
                        <button
                            type="button"
                            className={yearly ? 'on' : ''}
                            aria-pressed={yearly}
                            onClick={() => setYearly(true)}
                        >
                            Yearly <b className="free">2 months free</b>
                        </button>
                    </div>
                </div>
            </section>
            <section id="ps-pricing" className="ps-sec">
                <div className="wrap">
                    <div className="ps-plans">
                        <div className="plan" id="plan-send" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                            <div className="plan-top">
                                <span className="plan-name">Send</span>
                            </div>
                            <div className="plan-for">Transactional email for your app.</div>
                            <div className="plan-price">
                                <b>{price(5)}</b>
                                <span>{per}</span>
                            </div>
                            <div className="plan-yr">{other(5)}</div>
                            <ul className="inc">
                                <li>Domains and addresses, with DNS setup and verification</li>
                                <li>Templates, events log and suppressions</li>
                                <li>Deliverability safeguards: warm-up, DMARC check</li>
                                <li>Send API and MCP server for Claude and Codex</li>
                            </ul>
                            <div className="add-label">Add-ons</div>
                            <div className="addons" id="send-addons">
                                <button
                                    type="button"
                                    className={`addon pick ${inbox ? 'on' : ''}`}
                                    aria-pressed={inbox}
                                    onClick={() => setInbox(!inbox)}
                                >
                                    <span className="cbox">{inbox && <HeroIcon name="check" variant="micro" />}</span>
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
                                    <span>
                                        Inbox<small>Shared support inbox on your domain</small>
                                    </span>
                                    <span className="amt">
                                        +{price(10)} {per}
                                    </span>
                                </button>
                                <button
                                    type="button"
                                    className={`addon pick ${marketing ? 'on' : ''}`}
                                    aria-pressed={marketing}
                                    onClick={() => setMarketing(!marketing)}
                                >
                                    <span className="cbox">
                                        {marketing && <HeroIcon name="check" variant="micro" />}
                                    </span>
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
                                    <span>
                                        Marketing<small>Campaigns, contacts and lists API</small>
                                    </span>
                                    <span className="amt">
                                        +{price(20)} {per}
                                    </span>
                                </button>
                            </div>
                            <div className="plan-total" id="send-total">
                                <span>
                                    {['Send', inbox && 'Inbox', marketing && 'Marketing'].filter(Boolean).join(' + ')}
                                </span>
                                <b>
                                    {price(5 + (inbox ? 10 : 0) + (marketing ? 20 : 0))} {per}
                                </b>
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
                                    {price(5)}
                                    <small>{yearly ? 'a year' : 'a month'}</small>
                                </span>
                            </span>
                            <div className="plan-top">
                                <span className="plan-name">Engage</span>
                            </div>
                            <div className="plan-for">The bundle: Send, Inbox and Marketing together.</div>
                            <div className="plan-price">
                                <b>{price(30)}</b>
                                <span>{per}</span>
                            </div>
                            <div className="plan-yr">{other(30)}</div>
                            <ul className="inc">
                                <li>Everything in Send</li>
                                <li>Shared inbox with assign, status and saved replies</li>
                                <li>Campaigns, CSV import, signup and preference pages</li>
                                <li>Contacts and lists API, and the Campaign manager role</li>
                            </ul>
                            <div className="add-label">Included</div>
                            <div className="addons">
                                <div className="addon pick">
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
                                    <span>Send</span>
                                    <span className="amt">{price(5)}</span>
                                </div>
                                <div className="addon pick">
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
                                    <span>Inbox</span>
                                    <span className="amt">{price(10)}</span>
                                </div>
                                <div className="addon pick">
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
                                    <span>Marketing</span>
                                    <span className="amt">{price(20)}</span>
                                </div>
                            </div>
                            <div className="plan-total">
                                <span>
                                    Bought separately <s>{price(35)}</s>
                                </span>
                                <b>
                                    {price(30)} {per}
                                </b>
                            </div>
                            <Link href="/register" className="btn ink">
                                Start free trial
                            </Link>
                        </div>
                    </div>
                </div>
            </section>
            <section id="ps-trial" className="ps-sec">
                <div className="wrap">
                    <article
                        className="pcard wide"
                        id="trial-card"
                        style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                    >
                        <div className="pc-art">
                            <span className="soft" />
                            <span className="soft two" />
                            <div className="crop trial-crop" inert aria-hidden="true">
                                <div className="crop-h">
                                    Overview<small>Choose a plan</small>
                                </div>
                                <div className="tbar">
                                    <span className="tseed">
                                        <HeroIcon name="clock" variant="micro" />
                                    </span>
                                    <span>
                                        <b>Your trial ends in 5 days</b>
                                        <span className="t">Everything is unlocked until 20 Dec.</span>
                                    </span>
                                    <span className="cbtn pri">Choose a plan</span>
                                </div>
                                <div className="tunlock">
                                    <span>Send</span>
                                    <span>Inbox</span>
                                    <span>Marketing</span>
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
                                    <circle cx="12" cy="13" r="8" />
                                    <path d="M12 9v4l2.5 2M9 2h6" />
                                </svg>
                            </span>
                            <div className="pc-top">
                                <span className="pc-name">7-day free trial</span>
                            </div>
                            <p className="pc-line">
                                Everything unlocked. Try Send, Inbox and Marketing together, then pick the plan that
                                fits.
                            </p>
                            <div className="trial-chips">
                                <span className="chip">No card needed to start</span>
                                <span className="chip" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                    Billed by Creem
                                </span>
                            </div>
                        </div>
                    </article>
                    <p className="selfhost">
                        Prefer to run it yourself? Sesame can also be self-hosted. <a href="/docs/api">Read the docs</a>
                    </p>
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
                            <h2 className="sec-title">Plus AWS sending costs, billed by AWS.</h2>
                            <p className="sec-lead" style={{ color: '#5b4317' }}>
                                Sesame sends through your own Amazon SES account, so AWS bills you for sending directly,
                                at about $0.10 per 1,000 emails. Your Sesame plan is a flat fee and never changes with
                                volume.
                            </p>
                        </div>
                        <div className="ex-vol">
                            <span>Worked example: 100,000 emails a month</span>
                        </div>
                        <div className="receipts" id="cost-receipts">
                            <div className="receipt" style={{ rotate: '-4deg' }}>
                                <div className="bill-head">
                                    Amazon Web Services · SES<span className="tag">Paid to AWS</span>
                                </div>
                                <div className="bill-amt">
                                    <span className="approx">≈</span>$10<small>per month</small>
                                </div>
                                <div className="bill-note">
                                    <code>100 × $0.10</code> per 1,000 emails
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
                                    Sesame Mail · Send plan<span className="tag">Paid to Sesame</span>
                                </div>
                                <div className="bill-amt">
                                    $5<small>per month</small>
                                </div>
                                <div className="bill-note">Flat plan fee, billed by Creem.</div>
                            </div>
                        </div>
                        <div className="same-note">
                            <span>
                                <HeroIcon name="check-circle" variant="mini" />
                                Send more or less: your Sesame plan stays the same.
                            </span>
                        </div>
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
                        <h2 className="sec-title">Pricing questions.</h2>
                    </div>
                    <div className="qa-grid">
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Who handles billing and invoices?</b>
                                <p>
                                    Creem is our merchant of record. It takes the payment, sends your invoices and
                                    handles sales tax and VAT for you.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Can I cancel anytime?</b>
                                <p>
                                    Yes. Cancel from Settings whenever you like. Your plan stays active until the end of
                                    the period you have paid for.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>What happens after the 7-day trial?</b>
                                <p>
                                    Sending and campaigns pause until you choose a plan. Your data is kept, so you pick
                                    up exactly where you left off.
                                </p>
                            </div>
                        </div>
                        <div className="qcard">
                            <span className="qseed" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Can I change plan later?</b>
                                <p>
                                    Yes. Add or remove Inbox and Marketing, move to Engage, or switch between monthly
                                    and yearly at any time.
                                </p>
                            </div>
                        </div>
                        <div className="qcard" style={{ gridColumn: '1 / -1' }}>
                            <span className="qseed" style={{ '--c': 'var(--p-rose)' } as React.CSSProperties}>
                                <span>?</span>
                            </span>
                            <div>
                                <b>Do I need my own AWS account?</b>
                                <p>
                                    Yes. Sesame only runs on your own Amazon SES account. Connect it in one click with a
                                    CloudFormation stack, or paste a Role ARN or access keys.
                                </p>
                            </div>
                        </div>
                    </div>
                    <p className="faq-more">
                        Anything else? The <a href="/docs/api">docs</a> go into detail.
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
                            <h2>Bring your AWS. We'll bring the rest.</h2>
                            <p>Everything unlocked for 7 days. No card needed to start.</p>
                            <div className="ps-ctas">
                                <Link href="/register" className="btn ink lg">
                                    Start free trial <HeroIcon name="arrow-right" variant="mini" />
                                </Link>{' '}
                                <a className="btn ghost lg" href="/docs/api">
                                    Read the docs
                                </a>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </SiteLayout>
    );
}
