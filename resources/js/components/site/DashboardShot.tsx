// The app's overview, drawn at desktop size and scaled down into the screenshot frame on the landing and Send pages.
export default function DashboardShot() {
    return (
        <div className="shot-view" inert aria-hidden="true">
            <div className="shot-scale">
                <div id="app">
                    <div className="min-h-screen md:grid md:grid-cols-[224px_minmax(0,1fr)]" style={{}}>
                        <header
                            className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-side-line bg-side px-4 md:hidden"
                            style={{ display: 'none !important' }}
                        />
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
                                        <b className="block truncate font-semibold">Admin Workspace</b>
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
                                Search or do…<kbd className="ml-auto font-mono text-[11px]">⌘K</kbd>
                            </button>
                            <nav className="flex flex-col gap-0.5">
                                <span
                                    aria-current="page"
                                    className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline bg-side-active text-side-active-ink"
                                    style={{ '--c': 'var(--section-overview)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-senders)' } as React.CSSProperties}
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
                                    className="group flex min-h-[34px] flex-none items-center gap-[9px] rounded-[10px] py-1 pr-2 pl-[5px] font-semibold no-underline hover:no-underline text-ink hover:bg-side-hover"
                                    style={{ '--c': 'var(--section-inbox)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-templates)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-events)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-campaigns)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-audience)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-developers)' } as React.CSSProperties}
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
                                    style={{ '--c': 'var(--section-settings)' } as React.CSSProperties}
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
                                            TU
                                        </span>
                                        <span className="truncate">Test</span>
                                    </summary>
                                    <div className="absolute bottom-full left-0 mb-2 w-56 overflow-hidden rounded-[10px] border border-line bg-surface shadow-float">
                                        <div className="border-b border-line px-3.5 py-2.5">
                                            <div className="truncate font-semibold">Test User</div>
                                            <div className="truncate text-xs text-ink-muted">test@example.com</div>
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
                            className="w-full max-w-[1220px] px-[clamp(16px,3vw,36px)] pt-[18px] pb-[60px]"
                            style={{ '--section': 'var(--section-overview)' } as React.CSSProperties}
                        >
                            <div className="mb-3.5 flex flex-wrap items-center justify-between gap-3">
                                <div className="min-w-0">
                                    <div className="flex items-center gap-2.5">
                                        <h1 className="m-0">Good afternoon, Test</h1>
                                    </div>
                                    <p className="mt-px mb-0 max-w-[680px] text-[13px] text-ink-muted">
                                        3 things need you · 3 conversations unanswered · 2 regions
                                    </p>
                                </div>
                                <div className="flex gap-2">
                                    <span className="inline-flex cursor-pointer items-center justify-center rounded-control font-semibold whitespace-nowrap no-underline hover:no-underline active:translate-y-0.5 active:shadow-none disabled:cursor-not-allowed disabled:opacity-45 h-9 gap-2 px-3.5 text-[13.5px] bg-primary text-primary-ink shadow-button hover:bg-primary-soft ">
                                        New campaign
                                    </span>
                                </div>
                            </div>
                            <div className="mb-3 grid grid-cols-2 gap-2 lg:grid-cols-4">
                                <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
                                    <div className="flex text-xs text-ink-muted">
                                        Sent<span className="ml-auto">24 h</span>
                                    </div>
                                    <div className="flex items-baseline gap-1.5">
                                        <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                                            1,430
                                        </b>
                                    </div>
                                    <svg
                                        viewBox="0 0 100 24"
                                        preserveAspectRatio="none"
                                        className="h-6 w-full text-ink-muted"
                                        aria-hidden="true"
                                    >
                                        <polygon
                                            points="0,24 0,24 4.3478260869565215,24 8.695652173913043,24 13.043478260869565,24 17.391304347826086,24 21.73913043478261,17.333333333333336 26.08695652173913,24 30.434782608695656,24 34.78260869565217,24 39.130434782608695,24 43.47826086956522,24 47.82608695652174,24 52.17391304347826,24 56.52173913043478,24 60.86956521739131,24 65.21739130434783,24 69.56521739130434,24 73.91304347826086,24 78.26086956521739,24 82.6086956521739,17.333333333333336 86.95652173913044,24 91.30434782608695,24 95.65217391304348,4 100,24 100,24"
                                            className="fill-current opacity-15"
                                        />
                                        <polyline
                                            points="0,24 4.3478260869565215,24 8.695652173913043,24 13.043478260869565,24 17.391304347826086,24 21.73913043478261,17.333333333333336 26.08695652173913,24 30.434782608695656,24 34.78260869565217,24 39.130434782608695,24 43.47826086956522,24 47.82608695652174,24 52.17391304347826,24 56.52173913043478,24 60.86956521739131,24 65.21739130434783,24 69.56521739130434,24 73.91304347826086,24 78.26086956521739,24 82.6086956521739,17.333333333333336 86.95652173913044,24 91.30434782608695,24 95.65217391304348,4 100,24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.2"
                                            vectorEffect="non-scaling-stroke"
                                        />
                                    </svg>
                                    <small className="text-[11.5px] text-ink-muted"></small>
                                </div>
                                <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
                                    <div className="flex text-xs text-ink-muted">
                                        Delivered<span className="ml-auto">24 h</span>
                                    </div>
                                    <div className="flex items-baseline gap-1.5">
                                        <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                                            99.4%
                                        </b>
                                    </div>
                                    <svg
                                        viewBox="0 0 100 24"
                                        preserveAspectRatio="none"
                                        className="h-6 w-full text-ink-muted"
                                        aria-hidden="true"
                                    >
                                        <polygon
                                            points="0,24 0,24 4.3478260869565215,24 8.695652173913043,24 13.043478260869565,24 17.391304347826086,24 21.73913043478261,4 26.08695652173913,24 30.434782608695656,24 34.78260869565217,24 39.130434782608695,24 43.47826086956522,24 47.82608695652174,24 52.17391304347826,24 56.52173913043478,24 60.86956521739131,24 65.21739130434783,24 69.56521739130434,24 73.91304347826086,24 78.26086956521739,24 82.6086956521739,4 86.95652173913044,24 91.30434782608695,24 95.65217391304348,4 100,24 100,24"
                                            className="fill-current opacity-15"
                                        />
                                        <polyline
                                            points="0,24 4.3478260869565215,24 8.695652173913043,24 13.043478260869565,24 17.391304347826086,24 21.73913043478261,4 26.08695652173913,24 30.434782608695656,24 34.78260869565217,24 39.130434782608695,24 43.47826086956522,24 47.82608695652174,24 52.17391304347826,24 56.52173913043478,24 60.86956521739131,24 65.21739130434783,24 69.56521739130434,24 73.91304347826086,24 78.26086956521739,24 82.6086956521739,4 86.95652173913044,24 91.30434782608695,24 95.65217391304348,4 100,24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="1.2"
                                            vectorEffect="non-scaling-stroke"
                                        />
                                    </svg>
                                    <small className="text-[11.5px] text-ink-muted">1,421 of 1,430</small>
                                </div>
                                <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
                                    <div className="flex text-xs text-ink-muted">
                                        Bounce rate<span className="ml-auto">24 h</span>
                                    </div>
                                    <div className="flex items-baseline gap-1.5">
                                        <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                                            0.4%
                                        </b>
                                    </div>
                                    <div className="h-6" />
                                    <div className="flex items-center gap-2 text-[11.5px] text-ink-muted">
                                        <span className="h-1 w-12 flex-none overflow-hidden rounded-full bg-ink/10">
                                            <span className="block h-full rounded-full bg-ok" style={{ width: '8%' }} />
                                        </span>
                                        0.4% of AWS’s 5% limit
                                    </div>
                                </div>
                                <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
                                    <div className="flex text-xs text-ink-muted">
                                        Complaint rate<span className="ml-auto">24 h</span>
                                    </div>
                                    <div className="flex items-baseline gap-1.5">
                                        <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                                            0.000%
                                        </b>
                                    </div>
                                    <div className="h-6" />
                                    <div className="flex items-center gap-2 text-[11.5px] text-ink-muted">
                                        <span className="h-1 w-12 flex-none overflow-hidden rounded-full bg-ink/10">
                                            <span className="block h-full rounded-full bg-ok" style={{ width: '4%' }} />
                                        </span>
                                        0% of AWS’s 0.1% limit
                                    </div>
                                </div>
                            </div>
                            <div
                                id="overview-grid"
                                className="grid items-start gap-3 xl:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]"
                            >
                                <div className="flex flex-col gap-3">
                                    <section
                                        id="needs-you"
                                        className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                                    >
                                        <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                                            <div className="min-w-0 flex-1">
                                                <h2 className="m-0 flex items-center gap-2 text-[14.5px]">
                                                    Needs you <span className="qa-count">3</span>
                                                </h2>
                                            </div>
                                        </header>
                                        <div id="needs-list">
                                            <div className="qa-row" id="need-dns">
                                                <span
                                                    className="qa-seed"
                                                    style={{ '--c': 'var(--section-senders)' } as React.CSSProperties}
                                                >
                                                    <svg
                                                        viewBox="0 0 24 24"
                                                        fill="none"
                                                        stroke="currentColor"
                                                        strokeWidth="1.8"
                                                        strokeLinecap="round"
                                                        strokeLinejoin="round"
                                                    >
                                                        <circle cx="12" cy="12" r="9" />
                                                        <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
                                                    </svg>
                                                </span>
                                                <span className="qa-main">
                                                    <span className="qa-title">
                                                        news.sesame.dev is missing 1 DKIM record
                                                    </span>
                                                    <span className="qa-sub">
                                                        2 of 3 CNAME records found · last checked 14:52
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn primary" type="button">
                                                        <svg
                                                            viewBox="0 0 24 24"
                                                            fill="none"
                                                            stroke="currentColor"
                                                            strokeWidth="2"
                                                            strokeLinecap="round"
                                                            strokeLinejoin="round"
                                                        >
                                                            <path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7" />
                                                        </svg>
                                                        Check DNS now
                                                    </button>
                                                </span>
                                            </div>
                                            <div className="qa-row" id="need-sandbox">
                                                <span
                                                    className="qa-seed"
                                                    style={{ '--c': 'var(--section-settings)' } as React.CSSProperties}
                                                >
                                                    <svg
                                                        viewBox="0 0 24 24"
                                                        fill="none"
                                                        stroke="currentColor"
                                                        strokeWidth="1.8"
                                                        strokeLinecap="round"
                                                        strokeLinejoin="round"
                                                    >
                                                        <path d="M7 18a4.5 4.5 0 0 1-.7-8.95A5.5 5.5 0 0 1 17 8.5a4.75 4.75 0 0 1 .5 9.5z" />
                                                    </svg>
                                                </span>
                                                <span className="qa-main">
                                                    <span className="qa-title">us-east-1 is still in the sandbox</span>
                                                    <span className="qa-sub">
                                                        200 emails a day, to verified recipients only. AWS reviews
                                                        requests, usually within a day.
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn" type="button">
                                                        Request production access
                                                    </button>
                                                </span>
                                            </div>
                                            <div className="qa-row" id="need-mx">
                                                <span
                                                    className="qa-seed"
                                                    style={{ '--c': 'var(--section-inbox)' } as React.CSSProperties}
                                                >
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
                                                <span className="qa-main">
                                                    <span className="qa-title">Billing inbox can’t receive yet</span>
                                                    <span className="qa-sub">
                                                        The MX record for in.sesame.dev isn’t in DNS yet, so email to
                                                        billing@sesame.dev doesn’t arrive.
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn" type="button">
                                                        Show the record
                                                    </button>
                                                </span>
                                            </div>
                                        </div>
                                    </section>
                                    <section
                                        id="waiting-conversations"
                                        className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                                    >
                                        <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                                            <div className="min-w-0 flex-1">
                                                <h2 className="m-0 flex items-center gap-2 text-[14.5px]">
                                                    Oldest unanswered
                                                </h2>
                                            </div>
                                            <div className="flex shrink-0 items-center gap-2">
                                                <span className="flex items-center gap-3">
                                                    <span className="text-[13px] font-semibold whitespace-nowrap no-underline">
                                                        Go to inbox
                                                    </span>
                                                </span>
                                            </div>
                                        </header>
                                        <div id="waiting-list">
                                            <div className="qa-row">
                                                <span className="qa-avatar ini">HK</span>
                                                <span className="qa-main">
                                                    <span className="qa-title">
                                                        Hannah Kessler <span className="qa-inbox">in Support</span>
                                                        <span className="qa-wait">no reply 4 h</span>
                                                    </span>
                                                    <span className="qa-sub qa-ellipsis">
                                                        #12 · Invoice shows the wrong VAT number
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn" type="button">
                                                        Assign to me
                                                    </button>
                                                    <button className="qa-btn" type="button">
                                                        Reply
                                                    </button>
                                                    <button className="qa-btn" type="button">
                                                        Close
                                                    </button>
                                                </span>
                                            </div>
                                            <div className="qa-row">
                                                <span className="qa-avatar ini">OH</span>
                                                <span className="qa-main">
                                                    <span className="qa-title">
                                                        Omar Haddad <span className="qa-inbox">in Support</span>
                                                        <span className="qa-wait">no reply 2 h</span>
                                                    </span>
                                                    <span className="qa-sub qa-ellipsis">
                                                        #11 · Can’t verify our domain
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn" type="button">
                                                        Assign to me
                                                    </button>
                                                    <button className="qa-btn" type="button">
                                                        Reply
                                                    </button>
                                                    <button className="qa-btn" type="button">
                                                        Close
                                                    </button>
                                                </span>
                                            </div>
                                            <div className="qa-row">
                                                <span className="qa-avatar ini">LT</span>
                                                <span className="qa-main">
                                                    <span className="qa-title">
                                                        Linh Tran <span className="qa-inbox">in Sesame Mail</span>
                                                        <span className="qa-wait">no reply 1 h</span>
                                                    </span>
                                                    <span className="qa-sub qa-ellipsis">
                                                        #9 · Moving from our current email
                                                    </span>
                                                </span>
                                                <span className="qa-actions">
                                                    <button className="qa-btn" type="button">
                                                        Reply
                                                    </button>
                                                    <button className="qa-btn" type="button">
                                                        Archive
                                                    </button>
                                                </span>
                                            </div>
                                        </div>
                                    </section>
                                </div>
                                <div className="flex flex-col gap-3">
                                    <section
                                        id="regions-card"
                                        className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                                    >
                                        <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                                            <div className="min-w-0 flex-1">
                                                <h2 className="m-0 flex items-center gap-2 text-[14.5px]">Regions</h2>
                                            </div>
                                            <div className="flex shrink-0 items-center gap-2">
                                                <span className="flex items-center gap-3">
                                                    <span className="text-[13px] font-semibold whitespace-nowrap no-underline">
                                                        Add region
                                                    </span>
                                                    <span className="text-[13px] font-semibold whitespace-nowrap no-underline">
                                                        Manage
                                                    </span>
                                                </span>
                                            </div>
                                        </header>
                                        <div id="regions-list">
                                            <div className="qa-row qa-region">
                                                <div className="qa-region-top">
                                                    <code>eu-central-1</code>
                                                    <span className="qa-badge ok">
                                                        <span className="dot" />
                                                        Production
                                                    </span>
                                                    <span className="qa-region-num">1,284 / 50,000</span>
                                                </div>
                                                <div className="qa-bar">
                                                    <span style={{ width: '3%' }} />
                                                </div>
                                                <span className="qa-sub">Sent today · up to 14 emails a second</span>
                                            </div>
                                            <div className="qa-row qa-region">
                                                <div className="qa-region-top">
                                                    <code>us-east-1</code>
                                                    <span className="qa-badge warn">
                                                        <span className="dot" />
                                                        Sandbox
                                                    </span>
                                                    <span className="qa-region-num">146 / 200</span>
                                                </div>
                                                <div className="qa-bar warn">
                                                    <span style={{ width: '73%' }} />
                                                </div>
                                                <span className="qa-sub">
                                                    Sent today · 1 a second · verified recipients only
                                                </span>
                                            </div>
                                        </div>
                                    </section>
                                    <section
                                        id="latest-events"
                                        className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                                    >
                                        <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                                            <div className="min-w-0 flex-1">
                                                <h2 className="m-0 flex items-center gap-2 text-[14.5px]">
                                                    Latest events
                                                </h2>
                                            </div>
                                            <div className="flex shrink-0 items-center gap-2">
                                                <span className="flex items-center gap-3">
                                                    <span className="text-[13px] font-semibold whitespace-nowrap no-underline">
                                                        All events
                                                    </span>
                                                </span>
                                            </div>
                                        </header>
                                        <table className="data-table" style={{ tableLayout: 'fixed' }}>
                                            <colgroup>
                                                <col style={{ width: '64px' }} />
                                                <col style={{ width: '100px' }} />
                                                <col />
                                            </colgroup>
                                            <tbody>
                                                <tr>
                                                    <td className="text-ink-muted tabular-nums">15:26</td>
                                                    <td>
                                                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                                                            <span className="size-1.5 rounded-full bg-ok" />
                                                            Delivered
                                                        </span>
                                                    </td>
                                                    <td className="truncate">maria.rossi@fiorelli.it</td>
                                                </tr>
                                                <tr>
                                                    <td className="text-ink-muted tabular-nums">15:21</td>
                                                    <td>
                                                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                                                            <span className="size-1.5 rounded-full bg-ok" />
                                                            Delivered
                                                        </span>
                                                    </td>
                                                    <td className="truncate">j.becker@nordwerk.de</td>
                                                </tr>
                                                <tr>
                                                    <td className="text-ink-muted tabular-nums">15:18</td>
                                                    <td>
                                                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                                                            <span className="size-1.5 rounded-full bg-primary" />
                                                            Bounced
                                                        </span>
                                                    </td>
                                                    <td className="truncate">info@old-domain.example</td>
                                                </tr>
                                            </tbody>
                                        </table>
                                    </section>
                                    <section
                                        id="shortcuts"
                                        className="overflow-hidden rounded-card border border-line bg-surface shadow-card"
                                    >
                                        <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                                            <div className="min-w-0 flex-1">
                                                <h2 className="m-0 flex items-center gap-2 text-[14.5px]">Shortcuts</h2>
                                            </div>
                                            <kbd className="font-mono text-[11px] text-ink-muted">⌘K for more</kbd>
                                        </header>
                                        <div className="qa-shortcuts">
                                            <span className="qa-chip">
                                                <span
                                                    className="qa-seed sm"
                                                    style={{ '--c': 'var(--section-senders)' } as React.CSSProperties}
                                                >
                                                    <svg
                                                        viewBox="0 0 24 24"
                                                        fill="none"
                                                        stroke="currentColor"
                                                        strokeWidth="1.8"
                                                        strokeLinecap="round"
                                                        strokeLinejoin="round"
                                                    >
                                                        <circle cx="12" cy="12" r="9" />
                                                        <path d="M3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18" />
                                                    </svg>
                                                </span>
                                                Add address
                                            </span>
                                            <span className="qa-chip">
                                                <span
                                                    className="qa-seed sm"
                                                    style={{ '--c': 'var(--section-inbox)' } as React.CSSProperties}
                                                >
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
                                                Create inbox
                                            </span>
                                            <span className="qa-chip">
                                                <span
                                                    className="qa-seed sm"
                                                    style={{ '--c': 'var(--section-templates)' } as React.CSSProperties}
                                                >
                                                    <svg
                                                        viewBox="0 0 24 24"
                                                        fill="none"
                                                        stroke="currentColor"
                                                        strokeWidth="1.8"
                                                        strokeLinecap="round"
                                                        strokeLinejoin="round"
                                                    >
                                                        <path d="M6 3h9l4 4v14H6z" />
                                                        <path d="M14 3v5h5M9 13h7M9 17h5" />
                                                    </svg>
                                                </span>
                                                New template
                                            </span>
                                            <span className="qa-chip">
                                                <span
                                                    className="qa-seed sm"
                                                    style={
                                                        { '--c': 'var(--section-developers)' } as React.CSSProperties
                                                    }
                                                >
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
                                                API docs
                                            </span>
                                        </div>
                                    </section>
                                </div>
                            </div>
                        </main>
                    </div>
                </div>
            </div>
        </div>
    );
}
