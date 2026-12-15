import { Link } from '@inertiajs/react';

import HeroIcon from '@/components/site/HeroIcon';
import SiteLayout from '@/layouts/SiteLayout';

export default function Inbox() {
    return (
        <SiteLayout page="inbox">
            <section id="ps-hero" className="ps-sec">
                <div className="wrap hero-c">
                    <span className="eyebrow">
                        <span className="pip" />
                        Inbox, a shared support inbox
                    </span>
                    <h1 className="ps-h1">
                        Answer support email <em>as a team.</em>
                    </h1>
                    <p className="ps-sub">
                        Receive email on your own domain through Amazon SES, then assign, reply and close conversations
                        together, in the same app you send from.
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
                        <HeroIcon name="check-circle" variant="mini" />
                        Inbox, +$10/month on Send, or in Engage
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
                                    '--c': 'var(--p-blue)',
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
                                    '--c': 'var(--p-teal)',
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
                                    '--c': 'var(--p-peach)',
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
                                    '--c': 'var(--p-honey)',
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
                            <div className="shot-view" inert aria-hidden="true">
                                <div className="shot-scale">
                                    <div data-pf-body="" className="antialiased">
                                        <div id="app">
                                            <div className="ib-shell">
                                                <aside
                                                    className="flex-col gap-0.5 border-r border-side-line bg-side px-2.5 py-3 text-ink md:sticky md:top-0 md:flex md:h-screen md:overflow-auto hidden"
                                                    style={{}}
                                                >
                                                    <div className="flex items-center px-2 pt-0.5 pb-2.5">
                                                        <div className="flex items-center gap-2 font-display text-xl font-extrabold tracking-[-0.04em]">
                                                            <span className="seed relative mr-0.5 h-[21px] w-[15px] -rotate-[24deg] bg-primary">
                                                                <span className="seed absolute top-[3px] right-[3px] h-[7px] w-[5px] bg-white/70" />
                                                            </span>
                                                            sesame
                                                        </div>
                                                        <button
                                                            type="button"
                                                            aria-label="Close menu"
                                                            className="grid size-[38px] flex-none cursor-pointer place-items-center rounded-[10px] border border-side-line bg-surface text-ink md:hidden ml-auto"
                                                            style={{ display: 'none !important' }}
                                                        />
                                                    </div>
                                                    <div className="relative mb-2">
                                                        <button
                                                            type="button"
                                                            aria-expanded="false"
                                                            className="flex min-h-10 w-full items-center gap-[9px] rounded-[10px] border border-side-line bg-surface px-2 py-1.5 text-left text-ink enabled:cursor-pointer"
                                                        >
                                                            <span className="grid size-[26px] flex-none place-items-center rounded-lg bg-honey font-display text-[11px] font-bold text-bubble-ink">
                                                                AW
                                                            </span>
                                                            <span className="min-w-0 flex-1">
                                                                <b className="block truncate font-semibold">
                                                                    Admin Workspace
                                                                </b>
                                                                <small className="block truncate text-[11.5px] text-side-muted">
                                                                    Own AWS · eu-central-1
                                                                </small>
                                                            </span>
                                                            <span className="text-side-muted">↕</span>
                                                        </button>
                                                    </div>
                                                    <button
                                                        type="button"
                                                        className="mb-2.5 flex min-h-[34px] flex-none cursor-pointer items-center gap-2 rounded-lg border border-side-line bg-surface px-2.5 py-1.5 text-left text-side-muted max-md:hidden"
                                                    >
                                                        Search or do…
                                                        <kbd className="ml-auto font-mono text-[11px]">⌘K</kbd>
                                                    </button>
                                                    <nav className="flex flex-col gap-0.5">
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-overview)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M3 13h5l2 3h4l2-3h5" />
                                                                <path d="M5 5h14l2 8v6H3v-6z" />
                                                            </svg>
                                                            Overview
                                                        </span>
                                                        <div className="px-2 pt-3.5 pb-1 text-[11.5px] leading-4 font-semibold tracking-[.01em] text-side-muted">
                                                            Email
                                                        </div>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-senders)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <circle cx="12" cy="12" r="9" />
                                                                <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
                                                            </svg>
                                                            Addresses
                                                        </span>
                                                        <span
                                                            aria-current="page"
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline bg-side-active text-side-active-ink"
                                                            style={
                                                                { '--c': 'var(--section-inbox)' } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 -rotate-12"
                                                            >
                                                                <path d="M3 14h5l2 3h4l2-3h5v6H3z" />
                                                                <path d="M12 3v9M8.5 8.5 12 12l3.5-3.5" />
                                                            </svg>
                                                            Inbox
                                                            <span className="ml-auto rounded-full px-[7px] text-[11px] leading-[18px] font-semibold bg-[#2e2025] text-[#ffd760]">
                                                                3
                                                            </span>
                                                        </span>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-templates)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M6 3h9l4 4v14H6z" />
                                                                <path d="M14 3v5h5M9 13h7M9 17h5" />
                                                            </svg>
                                                            Templates
                                                        </span>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-events)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M3 12h4l3-8 4 16 3-8h4" />
                                                            </svg>
                                                            Events
                                                        </span>
                                                        <div className="px-2 pt-3.5 pb-1 text-[11.5px] leading-4 font-semibold tracking-[.01em] text-side-muted">
                                                            Marketing
                                                        </div>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-campaigns)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M4 10v4l12 5V5L4 10z" />
                                                                <path d="M16 9a3 3 0 0 1 0 6M7 14.5 8.5 20" />
                                                            </svg>
                                                            Campaigns
                                                        </span>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-audience)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <circle cx="9" cy="8" r="3.5" />
                                                                <path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 7M18 14a6.5 6.5 0 0 1 3.5 6" />
                                                            </svg>
                                                            Audience
                                                        </span>
                                                        <div className="px-2 pt-3.5 pb-1 text-[11.5px] leading-4 font-semibold tracking-[.01em] text-side-muted">
                                                            Workspace
                                                        </div>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-developers)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 4l-3 16" />
                                                            </svg>
                                                            Developers
                                                        </span>
                                                        <span
                                                            className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                                            style={
                                                                {
                                                                    '--c': 'var(--section-settings)',
                                                                } as React.CSSProperties
                                                            }
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="seed size-6 flex-none bg-(--c) p-[4.5px] text-bubble-ink transition-transform group-hover:-rotate-12 "
                                                            >
                                                                <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
                                                                <circle cx="12" cy="12" r="3" />
                                                            </svg>
                                                            Settings
                                                        </span>
                                                    </nav>
                                                    <div className="mt-auto flex items-center gap-2 border-t border-side-line px-2 pt-2.5 pb-0.5">
                                                        <details className="relative min-w-0">
                                                            <summary className="flex cursor-pointer list-none items-center gap-2 [&::-webkit-details-marker]:hidden">
                                                                <span className="grid size-7 flex-none place-items-center rounded-full bg-honey text-[11px] font-bold text-bubble-ink">
                                                                    MH
                                                                </span>
                                                                <span className="truncate">Maren</span>
                                                            </summary>
                                                            <div className="absolute bottom-full left-0 mb-2 w-56 overflow-hidden rounded-[10px] border border-line bg-surface shadow-float">
                                                                <div className="border-b border-line px-3.5 py-2.5">
                                                                    <div className="truncate font-semibold">
                                                                        Maren Holt
                                                                    </div>
                                                                    <div className="truncate text-xs text-ink-muted">
                                                                        maren@sesamemail.app
                                                                    </div>
                                                                </div>
                                                                <button
                                                                    className="w-full cursor-pointer px-3.5 py-2.5 text-left text-[13px] hover:bg-fill"
                                                                    type="button"
                                                                >
                                                                    Log out
                                                                </button>
                                                            </div>
                                                        </details>
                                                        <button
                                                            type="button"
                                                            aria-label="Switch to dark mode"
                                                            title="Switch to dark mode"
                                                            className="ml-auto grid size-[34px] flex-none cursor-pointer place-items-center rounded-full border border-side-line bg-transparent text-side-muted hover:text-ink"
                                                        >
                                                            <svg
                                                                viewBox="0 0 24 24"
                                                                fill="none"
                                                                stroke="currentColor"
                                                                strokeWidth="1.8"
                                                                strokeLinecap="round"
                                                                strokeLinejoin="round"
                                                                aria-hidden="true"
                                                                className="size-[17px]"
                                                            >
                                                                <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" />
                                                            </svg>
                                                        </button>
                                                    </div>
                                                </aside>
                                                <main
                                                    id="inbox"
                                                    style={
                                                        { '--section': 'var(--section-inbox)' } as React.CSSProperties
                                                    }
                                                >
                                                    <section id="list">
                                                        <header id="list-bar">
                                                            <span id="inbox-switcher" title="Switch inbox">
                                                                <span className="seedi">
                                                                    <HeroIcon name="inbox" variant="outline" />
                                                                </span>
                                                                <span style={{ minWidth: '0' }}>
                                                                    <b>
                                                                        Sesame Mail
                                                                        <HeroIcon name="chevron-down" variant="micro" />
                                                                    </b>
                                                                    <small>contact@sesamemail.app</small>
                                                                </span>
                                                            </span>{' '}
                                                            <span className="ib-btn" title="Search (/)">
                                                                <HeroIcon name="magnifying-glass" variant="micro" />
                                                            </span>{' '}
                                                            <span className="ib-btn" title="Spam, inbox settings">
                                                                <HeroIcon name="ellipsis-horizontal" variant="micro" />
                                                            </span>
                                                        </header>
                                                        <header className="l-head" id="list-header">
                                                            <div className="filter-row">
                                                                <div id="categories">
                                                                    <span className="cat on">
                                                                        Inbox<span className="n">7</span>
                                                                    </span>
                                                                    <span className="cat">
                                                                        Unread<span className="n">1</span>
                                                                    </span>
                                                                    <span className="cat">Archived</span>
                                                                </div>
                                                                <span className="chip" id="sort-filter">
                                                                    Newest
                                                                    <HeroIcon name="arrows-up-down" variant="micro" />
                                                                </span>
                                                            </div>
                                                        </header>
                                                        <div id="rows" style={{ flex: '1', overflow: 'auto' }}>
                                                            <span className="row unread">
                                                                <span className="lead">
                                                                    <span className="dot" />
                                                                </span>
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Hugo Martin</b>
                                                                        <span className="meta">
                                                                            <span className="t">15:18</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Speaking at our March meetup?
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            We host a monthly evening for product people
                                                                            in Lyon and would love a talk on…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row active">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Elif Yilmaz</b>
                                                                        <span className="meta">
                                                                            <HeroIcon
                                                                                name="arrow-uturn-left"
                                                                                variant="micro"
                                                                                style={{
                                                                                    width: '13px',
                                                                                    height: '13px',
                                                                                }}
                                                                            />
                                                                            <span className="t">14:58</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Moving our newsletter over from our current
                                                                        email
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            Perfect, that's exactly what we needed. One
                                                                            more thing about the sender name…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Nadia Petrova</b>
                                                                        <span className="meta">
                                                                            <span className="t">12:05</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Press kit for an article on email tools
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            I'm writing a roundup for a design weekly
                                                                            and wondered if you have…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Ryan Chen</b>
                                                                        <span className="meta">
                                                                            <span className="t">10:41</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">Pricing for a nonprofit</div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            We're a small charity sending about 20,000
                                                                            emails a month and…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Chiara Bianchi</b>
                                                                        <span className="meta">
                                                                            <span className="t">Yesterday</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Thank you for the quick setup
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            Just wanted to say the domain setup took ten
                                                                            minutes, which never happens…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Kofi Boateng</b>
                                                                        <span className="meta">
                                                                            <span className="t">Tuesday</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Is there an API for contact lists?
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            We'd like to add people to a list from our
                                                                            signup form without…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>{' '}
                                                            <span className="row">
                                                                <span className="lead" />
                                                                <div>
                                                                    <div className="r1">
                                                                        <b className="who">Isabel Moreno</b>
                                                                        <span className="meta">
                                                                            <span className="t">Monday</span>
                                                                        </span>
                                                                    </div>
                                                                    <div className="subj">
                                                                        Partnership with our booking platform
                                                                    </div>
                                                                    <div className="r3">
                                                                        <span className="prev">
                                                                            We run a booking tool for yoga studios and
                                                                            our customers keep asking…
                                                                        </span>
                                                                    </div>
                                                                </div>
                                                            </span>
                                                        </div>
                                                    </section>
                                                    <section id="conversation">
                                                        <header className="c-head" id="conversation-header">
                                                            <div className="c-crumb">
                                                                <span>contact@sesamemail.app</span>·<span>Today</span>
                                                                <span className="c-nav">
                                                                    <b title="Previous (k)">
                                                                        <HeroIcon name="chevron-up" variant="micro" />
                                                                    </b>
                                                                    <b title="Next (j)">
                                                                        <HeroIcon name="chevron-down" variant="micro" />
                                                                    </b>
                                                                    <span className="sep" />
                                                                    <b className="on" title="Hide sender details (i)">
                                                                        <HeroIcon name="user-circle" variant="micro" />
                                                                    </b>
                                                                </span>
                                                            </div>
                                                            <div>
                                                                <h2 className="c-title">
                                                                    Moving our newsletter over from our current email
                                                                </h2>
                                                            </div>
                                                            <div className="c-tools" id="conversation-controls">
                                                                <span className="sel-btn">
                                                                    <HeroIcon name="archive-box" variant="micro" />
                                                                    Archive<kbd className="ib-kbd">e</kbd>
                                                                </span>{' '}
                                                                <span className="sel-btn">
                                                                    <HeroIcon name="envelope" variant="micro" />
                                                                    Mark unread<kbd className="ib-kbd">u</kbd>
                                                                </span>{' '}
                                                                <span className="sel-btn">
                                                                    <HeroIcon name="no-symbol" variant="micro" />
                                                                    Spam
                                                                </span>
                                                            </div>
                                                        </header>
                                                        <div id="thread">
                                                            <div className="msg collapsed">
                                                                <HeroIcon
                                                                    name="chevron-up-down"
                                                                    variant="micro"
                                                                    style={{ width: '14px', height: '14px' }}
                                                                />
                                                                <span>
                                                                    <b style={{ color: 'var(--color-ink)' }}>
                                                                        1 earlier message
                                                                    </b>{' '}
                                                                    · Elif Yilmaz
                                                                </span>
                                                                <span>14:32</span>
                                                            </div>
                                                            <div className="msg">
                                                                <span className="ava ini">MH</span>
                                                                <div>
                                                                    <div className="mh">
                                                                        <b>Maren Holt</b>
                                                                        <span className="r">
                                                                            <span className="tag good">
                                                                                <span className="s" />
                                                                                Delivered
                                                                            </span>
                                                                            14:44
                                                                        </span>
                                                                    </div>
                                                                    <div className="body">
                                                                        <p>
                                                                            Hi Elif, yes to both. Import the list as a
                                                                            CSV and add your unsubscribes to the
                                                                            suppression list, so nobody who left hears
                                                                            from you again.
                                                                        </p>
                                                                    </div>
                                                                </div>
                                                            </div>
                                                            <div className="msg">
                                                                <span className="ava ini">EY</span>
                                                                <div>
                                                                    <div className="mh">
                                                                        <b>Elif Yilmaz</b>
                                                                        <span className="r">
                                                                            <span
                                                                                className="vd"
                                                                                title="Spam check passed, virus check passed"
                                                                            >
                                                                                <HeroIcon
                                                                                    name="shield-check"
                                                                                    variant="micro"
                                                                                />
                                                                                Checks passed
                                                                            </span>
                                                                            14:58
                                                                        </span>
                                                                    </div>
                                                                    <div className="body">
                                                                        <p>
                                                                            Perfect, that's exactly what we needed. One
                                                                            more thing: can the sender name say "Koru
                                                                            Studio" while the address stays
                                                                            hello@koru-studio.com?
                                                                        </p>
                                                                        <p style={{ marginTop: '8px' }}>Thanks, Elif</p>
                                                                    </div>
                                                                </div>
                                                            </div>
                                                        </div>
                                                        <div id="composer">
                                                            <div className="cp-tabs">
                                                                <span className="on">
                                                                    <HeroIcon name="arrow-uturn-left" variant="micro" />
                                                                    Reply<kbd className="ib-kbd">r</kbd>
                                                                </span>
                                                                <span>
                                                                    <HeroIcon name="lock-closed" variant="micro" />
                                                                    Internal note<kbd className="ib-kbd">n</kbd>
                                                                </span>
                                                                <span className="to">
                                                                    To <b>Elif Yilmaz</b>
                                                                </span>
                                                            </div>
                                                            <div className="cp-text">
                                                                Hi Elif, yes. Set the sender name on the address in
                                                                Addresses and every email shows Koru Studio.
                                                            </div>
                                                            <div className="cp-foot">
                                                                <span className="hint">
                                                                    <kbd className="ib-kbd">/</kbd>saved replies
                                                                </span>
                                                                <span className="btn-s">Send and archive</span>
                                                                <span className="btn-p">
                                                                    Send<kbd>⌘↵</kbd>
                                                                </span>
                                                            </div>
                                                        </div>
                                                    </section>
                                                    <aside id="customer" aria-label="Sender details">
                                                        <div className="cu-top">
                                                            Sender
                                                            <span className="x" title="Close (i)">
                                                                <HeroIcon name="x-mark" variant="micro" />
                                                            </span>
                                                        </div>
                                                        <div className="cu-head" id="customer-identity">
                                                            <div className="cu-id">
                                                                <span className="ava ini">EY</span>
                                                                <div style={{ minWidth: '0' }}>
                                                                    <b>Elif Yilmaz</b>
                                                                    <small>elif@koru-studio.com</small>
                                                                </div>
                                                            </div>
                                                            <div className="cu-acts">
                                                                <span>
                                                                    <HeroIcon name="user-plus" variant="micro" />
                                                                    Add to Audience
                                                                </span>
                                                                <span
                                                                    title="Copy email"
                                                                    style={{ flex: 'none', width: '32px' }}
                                                                >
                                                                    <HeroIcon name="clipboard" variant="micro" />
                                                                </span>
                                                            </div>
                                                        </div>
                                                        <div className="cu-sec" id="customer-details">
                                                            <dl className="cu-kv">
                                                                <dt>Contact</dt>
                                                                <dd>
                                                                    <span className="tag neutral">Not in Audience</span>
                                                                </dd>
                                                                <dt>Company</dt>
                                                                <dd>Koru Studio</dd>
                                                                <dt>Website</dt>
                                                                <dd>koru-studio.com</dd>
                                                                <dt>Local time</dt>
                                                                <dd>16:58 · Istanbul</dd>
                                                                <dt>First email</dt>
                                                                <dd>Today, 14:32</dd>
                                                            </dl>
                                                        </div>
                                                        <div className="cu-sec" id="customer-emails">
                                                            <h3>In this conversation</h3>
                                                            <dl className="cu-kv">
                                                                <dt>Messages</dt>
                                                                <dd>3 · 2 from Elif</dd>
                                                                <dt>Your reply</dt>
                                                                <dd>
                                                                    <span className="tag good">
                                                                        <span className="s" />
                                                                        Delivered
                                                                    </span>
                                                                </dd>
                                                                <dt>Opened</dt>
                                                                <dd>14:46</dd>
                                                            </dl>
                                                        </div>
                                                        <div
                                                            className="cu-sec"
                                                            id="customer-conversations"
                                                            style={{ borderBottom: '0' }}
                                                        >
                                                            <h3>
                                                                Earlier conversations<span>0</span>
                                                            </h3>
                                                            <p
                                                                style={{
                                                                    fontSize: '12.5px',
                                                                    lineHeight: '18px',
                                                                    color: 'var(--color-ink-muted)',
                                                                    margin: '0',
                                                                }}
                                                            >
                                                                This is the first time Elif has written to Sesame Mail.
                                                            </p>
                                                        </div>
                                                    </aside>
                                                </main>
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>
                        <div className="callout" style={{ left: '0', top: '300px', rotate: '-3deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}>
                                <HeroIcon name="user-group" variant="outline" />
                            </span>
                            <div>
                                <b>Assign and track status</b>
                                <span className="t">
                                    Every conversation has an owner, so nothing is answered twice.
                                </span>
                            </div>
                        </div>
                        <div className="callout" style={{ right: '0', top: '440px', rotate: '2.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}>
                                <HeroIcon name="globe-alt" variant="outline" />
                            </span>
                            <div>
                                <b>From your own address</b>
                                <span className="t">
                                    Replies go out through your SES, from the address they came in on.
                                </span>
                            </div>
                        </div>
                        <div className="callout" style={{ left: '110px', bottom: '0', rotate: '-1.5deg' }}>
                            <span className="tile" style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}>
                                <HeroIcon name="chat-bubble-left-right" variant="outline" />
                            </span>
                            <div>
                                <b>Saved replies with /</b>
                                <span className="t">
                                    Drop a saved answer into any reply, then edit it before you send.
                                </span>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
            <section id="ps-features" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            What Inbox does
                        </span>
                        <h2 className="sec-title">Every reply, from your own address.</h2>
                        <p className="sec-lead">
                            Inbox turns the addresses you already send from into a support desk your whole team can work
                            in.
                        </p>
                    </div>
                    <div className="pcards" id="feature-cards">
                        <article
                            className="pcard"
                            id="card-receive"
                            style={{ '--c': 'var(--p-blue)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Receiving<small>support@yourdomain.com</small>
                                    </div>
                                    <div className="crow">
                                        <span className="mx">MX</span>
                                        <span className="ad mono">10 inbound-smtp.eu-central-1.amazonaws.com</span>
                                        <span className="cbadge ok">Verified</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ad" style={{ color: 'var(--muted)' }}>
                                            Last checked 14:52 · eu-central-1
                                        </span>
                                    </div>
                                    <div className="cfoot">
                                        <span className="cbtn">Customer</span>
                                        <HeroIcon
                                            name="arrow-right"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px', color: 'var(--muted)' }}
                                        />
                                        <span className="cbtn">Your SES</span>
                                        <HeroIcon
                                            name="arrow-right"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px', color: 'var(--muted)' }}
                                        />
                                        <span className="cbtn pri">Support inbox</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="globe-alt" variant="outline" />
                                </span>
                                <h3 className="fc-title">Receive on your own domain, through SES.</h3>
                                <p className="fc-text">
                                    Email to support@yourdomain.com arrives through your own Amazon SES account and
                                    lands in Sesame. Add one MX record and Sesame checks it for you.
                                </p>
                                <ul className="pc-list">
                                    <li>Your domain, your addresses, your AWS account</li>
                                    <li>DNS setup and verification shown step by step</li>
                                    <li>Replies go out from the same address they came in on</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-assign"
                            style={{ '--c': 'var(--p-teal)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true" style={{ rotate: '2deg' }}>
                                    <div className="crop-h">
                                        Support<small>3 open</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">MH</span>
                                        <span className="cv">
                                            <b>#12 · Invoice shows the wrong VAT number</b>
                                            <span>Maren Holt</span>
                                        </span>
                                        <span className="cbadge">Open</span>
                                    </div>
                                    <div className="crow on">
                                        <span className="ini">
                                            <HeroIcon
                                                name="user-plus"
                                                variant="micro"
                                                style={{ width: '12px', height: '12px' }}
                                            />
                                        </span>
                                        <span className="cv">
                                            <b>#11 · Can't verify our domain</b>
                                            <span>Unassigned</span>
                                        </span>
                                        <span className="cbadge">Open</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">TB</span>
                                        <span className="cv">
                                            <b>#9 · Moving from our current email</b>
                                            <span>Tunde Bakare</span>
                                        </span>
                                        <span className="cbadge">Open</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">LS</span>
                                        <span className="cv">
                                            <b>#8 · Sender name for our newsletter</b>
                                            <span>Lena Schulz</span>
                                        </span>
                                        <span className="cbadge mute">Closed</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="user-group" variant="outline" />
                                </span>
                                <h3 className="fc-title">One shared inbox. Everyone knows who has it.</h3>
                                <p className="fc-text">
                                    Your team works from the same support inbox. Assign each conversation to a teammate
                                    and track its status, so nothing gets answered twice or not at all.
                                </p>
                                <ul className="pc-list">
                                    <li>A shared support inbox for the whole team</li>
                                    <li>Assign conversations to a teammate, or to yourself</li>
                                    <li>Track each conversation's status until it's done</li>
                                </ul>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-replies"
                            style={{ '--c': 'var(--p-peach)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Saved replies<small>type / to pick</small>
                                    </div>
                                    <div className="crow on">
                                        <HeroIcon
                                            name="document-text"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Verify your domain</span>
                                        <span className="k">dns</span>
                                    </div>
                                    <div className="crow">
                                        <HeroIcon
                                            name="document-text"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Import a list from CSV</span>
                                        <span className="k">csv</span>
                                    </div>
                                    <div className="crow">
                                        <HeroIcon
                                            name="document-text"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Request SES production access</span>
                                        <span className="k">ses</span>
                                    </div>
                                    <div className="cfield">
                                        Hi Omar, thanks for the screenshot.<span className="slash">/dns</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="chat-bubble-left-right" variant="outline" />
                                </span>
                                <h3 className="fc-title">Saved replies for the questions you get every week.</h3>
                                <p className="fc-text">
                                    Write the answer once, save it, and drop it into any reply with a keystroke. Edit it
                                    for the person before you send.
                                </p>
                                <ul className="pc-list">
                                    <li>Saved replies the whole team can use</li>
                                    <li>Type / in the reply box to pick one</li>
                                </ul>
                            </div>
                        </article>
                    </div>
                </div>
            </section>
            <section id="ps-details" className="ps-sec">
                <div className="wrap">
                    <div className="ps-center">
                        <span className="kicker">
                            <span className="pip" />
                            And the details
                        </span>
                        <h2 className="sec-title">Small things that make support feel finished.</h2>
                    </div>
                    <div className="pcards" id="detail-cards">
                        <article
                            className="pcard"
                            id="card-closing"
                            style={{ '--c': 'var(--p-green)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop mail-crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Closing email<small>sent on close</small>
                                    </div>
                                    <div className="mm">
                                        <div className="mm-from">
                                            <b>Support</b> · support@yourdomain.com
                                        </div>
                                        <div className="mm-subj">Re: Can't verify our domain [#11]</div>
                                        <div className="mm-body">
                                            We've marked your conversation as done. Just reply to this email if you need
                                            anything else.
                                        </div>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="envelope-open" variant="outline" />
                                </span>
                                <h3 className="fc-title">A closing email</h3>
                                <p className="fc-text">
                                    When a conversation is closed, the customer gets a short email saying so, from your
                                    address.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-cmdk"
                            style={{ '--c': 'var(--p-lilac)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true" style={{ rotate: '2deg' }}>
                                    <div className="cfield" style={{ marginTop: '10px' }}>
                                        <HeroIcon
                                            name="magnifying-glass"
                                            variant="micro"
                                            style={{ width: '12px', height: '12px', marginRight: '6px' }}
                                        />
                                        <span style={{ color: 'var(--ink)', fontWeight: '600' }}>assign</span>
                                        <span
                                            className="k"
                                            style={{ marginLeft: 'auto', fontFamily: 'var(--mono)', fontSize: '10px' }}
                                        >
                                            esc
                                        </span>
                                    </div>
                                    <div style={{ height: '6px' }} />
                                    <div className="crow on">
                                        <HeroIcon
                                            name="user"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Assign to me</span>
                                        <span className="k">#11</span>
                                    </div>
                                    <div className="crow">
                                        <HeroIcon
                                            name="user"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Assign to Tunde Bakare</span>
                                        <span className="k">#11</span>
                                    </div>
                                    <div className="crow">
                                        <HeroIcon
                                            name="user"
                                            variant="micro"
                                            style={{ width: '13px', height: '13px', color: 'var(--muted)' }}
                                        />
                                        <span className="ad">Assign to Lena Schulz</span>
                                        <span className="k">#11</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="command-line" variant="outline" />
                                </span>
                                <h3 className="fc-title">⌘K for everything</h3>
                                <p className="fc-text">
                                    Open the command menu to jump to a conversation or assign it, without reaching for
                                    the mouse.
                                </p>
                            </div>
                        </article>
                        <article
                            className="pcard"
                            id="card-roles"
                            style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}
                        >
                            <div className="pc-art">
                                <span className="soft" />
                                <span className="soft two" />
                                <div className="crop" inert aria-hidden="true">
                                    <div className="crop-h">
                                        Team<small>Invite</small>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">MH</span>
                                        <span className="cv">
                                            <b>Maren Holt</b>
                                        </span>
                                        <span className="role">Owner</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">TB</span>
                                        <span className="cv">
                                            <b>Tunde Bakare</b>
                                        </span>
                                        <span className="role">Admin</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">LS</span>
                                        <span className="cv">
                                            <b>Lena Schulz</b>
                                        </span>
                                        <span className="role">Developer</span>
                                    </div>
                                    <div className="crow">
                                        <span className="ini">JW</span>
                                        <span className="cv">
                                            <b>Ji-woo Park</b>
                                        </span>
                                        <span className="role">Campaign manager</span>
                                    </div>
                                </div>
                            </div>
                            <div className="pc-body">
                                <span className="pc-badge">
                                    <HeroIcon name="shield-check" variant="outline" />
                                </span>
                                <h3 className="fc-title">Team roles</h3>
                                <p className="fc-text">
                                    Invite your team with the role that fits, in a workspace of its own: Owner, Admin,
                                    Developer or Campaign manager.
                                </p>
                            </div>
                        </article>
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
                        <h2 className="sec-title">Add Inbox to Send for $10 a month.</h2>
                        <p className="sec-lead">
                            Or get it in Engage, with Send and Marketing. AWS bills your SES usage directly, at AWS
                            prices.
                        </p>
                    </div>
                    <div className="ps-plans">
                        <div className="plan" id="plan-send-inbox">
                            <div className="plan-top">
                                <span className="plan-name">Send + Inbox</span>
                            </div>
                            <div className="plan-for">Transactional email and a shared support inbox.</div>
                            <div className="plan-price">
                                <b>$15</b>
                                <span>/ month</span>
                            </div>
                            <div className="plan-yr">Send $5 + Inbox add-on $10</div>
                            <div className="addons">
                                <div className="addon">
                                    <span className="tile" style={{ '--c': 'var(--p-honey)' } as React.CSSProperties}>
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
                                    Send<span className="amt">$5 / month</span>
                                </div>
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
                    <div className="note-stks" style={{ '--c': 'var(--p-green)' } as React.CSSProperties}>
                        <span className="chip">7-day free trial, everything unlocked</span>
                        <span className="chip">No card needed to start</span>
                        <span className="chip">AWS bills SES usage separately</span>
                        <span className="chip" style={{ background: 'var(--honey)', borderColor: '#f0c440' }}>
                            <Link href="/pricing">See full pricing →</Link>
                        </span>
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
                            <h2>Your support inbox, on your own domain.</h2>
                            <p>Try Inbox with everything unlocked for 7 days. No card needed to start.</p>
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
