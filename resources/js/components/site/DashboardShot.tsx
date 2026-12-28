import { EventDot } from '@/components/EventPill';
import { type Need, NeedRow } from '@/components/Needs';
import { Limit, Stat } from '@/components/Stats';
import RegionStatus from '@/components/aws/RegionStatus';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Icon, { type IconName } from '@/components/ui/Icon';
import Meter from '@/components/ui/Meter';
import PageHeader from '@/components/ui/PageHeader';
import ProgressBar from '@/components/ui/ProgressBar';
import { Avatar, CountBadge, Counted, Logo } from '@/components/ui/primitives';
import { number } from '@/lib/format';

const nav: { group?: string; items: { icon: IconName; label: string; badge?: number }[] }[] = [
    {
        items: [
            { icon: 'overview', label: 'Overview' },
            { icon: 'inbox', label: 'Inbox', badge: 1 },
        ],
    },
    {
        group: 'Send',
        items: [
            { icon: 'campaigns', label: 'Campaigns' },
            { icon: 'automations', label: 'Automations' },
            { icon: 'templates', label: 'Templates' },
            { icon: 'audience', label: 'Audience' },
        ],
    },
    {
        group: 'Delivery',
        items: [
            { icon: 'senders', label: 'Addresses' },
            { icon: 'events', label: 'Events' },
            { icon: 'deliverability', label: 'Deliverability' },
        ],
    },
    {
        group: 'Workspace',
        items: [
            { icon: 'developers', label: 'Developers' },
            { icon: 'settings', label: 'Settings' },
        ],
    },
];

const needs: Need[] = [
    {
        tone: 'warn',
        icon: 'senders',
        title: 'news.kitebarrow.com is waiting for its DNS records',
        detail: 'Sesame checks on its own, and AWS keeps trying for up to 72 hours.',
        action: { label: 'Check DNS now', onClick() {}, primary: true },
    },
    {
        tone: 'warn',
        icon: 'inbox',
        title: 'Billing hasn’t received any email yet',
        detail: 'Check it’s forwarded or its DNS record is in place, then send a test.',
        action: { label: 'Finish setup', onClick() {} },
    },
];

const unanswered = [
    { name: 'Otis Bellamy', wait: '5 hours', subject: '#1043 · Love the new timeline view', assigned: true },
    { name: 'Saskia Vandermeer', wait: '3 hours', subject: '#1044 · Invoice needs our VAT number' },
    { name: 'Hugo Delacroix', wait: '2 hours', subject: '#1045 · Export all boards to PDF' },
];

const engagement = [
    { label: 'Opened', count: 3488, share: '37.9%' },
    { label: 'Clicked', count: 814, share: '8.8%' },
    { label: 'Unsubscribed', count: 0, share: '0.00%' },
];

const regions = [
    { name: 'eu-west-1', sent: 31842, max: 200000, rate: 80 },
    { name: 'us-east-1', sent: 8215, max: 100000, rate: 40 },
];

const events = [
    { type: 'delivery', recipient: 'ada.hollis@maplequill.co' },
    { type: 'send', recipient: 'ada.hollis@maplequill.co' },
    { type: 'delivery', recipient: 'gideon.fontaine@veltrastudio.co' },
];

const sent = [16, 13, 12, 10, 8, 7, 6, 4, 2, 2, 5, 9, 11, 11, 14, 16, 18, 19, 19, 73, 92, 19, 18, 200];
const delivered = [
    99, 99, 99, 99, 99, 100, 99, 100, 100, 100, 100, 100, 98, 99, 98, 99, 100, 99, 99, 99, 99, 99, 99, 99,
];
const bounced = [33, 80, 44, 111, 70, 0, 84, 0, 0, 0, 0, 0, 200, 141, 189, 34, 0, 29, 0, 44, 53, 28, 31, 49];

// The app's overview, drawn at desktop size and scaled down into the screenshot frame on the landing and Send pages.
export default function DashboardShot() {
    return (
        <div className="shot-view" inert aria-hidden="true">
            <div className="shot-scale">
                <div className="grid h-[800px] grid-cols-[224px_minmax(0,1fr)]">
                    <Sidebar />
                    <div className="px-9 pt-[18px]">
                        <PageHeader
                            title="Good evening, Maya"
                            description="2 things need you · 3 conversations unanswered · 1 campaign sending · 2 regions"
                            actions={<Button>New campaign</Button>}
                        />
                        <div className="mb-3 grid grid-cols-4 gap-2">
                            <Stat
                                label="Sent"
                                value="17,955"
                                change={{ text: '+106%', good: true }}
                                series={sent}
                                note="8,730 the day before"
                            />
                            <Stat
                                label="Delivered"
                                value="99.7%"
                                change={{ text: '+0.1%', good: true }}
                                series={delivered}
                                note="17,898 of 17,955"
                            />
                            <Stat
                                label="Bounce rate"
                                value="0.3%"
                                change={{ text: '↓ 0.06%', good: true }}
                                series={bounced}
                            >
                                <Limit rate={0.003} limit={0.05} label="5%" />
                            </Stat>
                            <Stat
                                label="Complaint rate"
                                value="0.000%"
                                change={{ text: 'No change', good: null }}
                                series={[]}
                            >
                                <Limit rate={0} limit={0.001} label="0.1%" />
                            </Stat>
                        </div>
                        <div className="grid grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)] items-start gap-3">
                            <div className="flex flex-col gap-3">
                                <Card title={<Counted count={needs.length}>Needs you</Counted>} flush>
                                    {needs.map((need) => (
                                        <NeedRow key={need.title} need={need} buttons />
                                    ))}
                                </Card>
                                <Unanswered />
                            </div>
                            <div className="flex flex-col gap-3">
                                <SendingNow />
                                <Regions />
                                <LatestEvents />
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}

function Sidebar() {
    return (
        <aside className="flex flex-col gap-0.5 border-r border-side-line bg-side px-2.5 py-3 text-ink">
            <div className="px-2 pt-0.5 pb-2.5">
                <Logo />
            </div>
            <div className="mb-2.5 flex min-h-[34px] items-center rounded-lg border border-side-line bg-surface px-2.5 py-1.5 text-side-muted">
                Search or do…
                <kbd className="ml-auto font-mono text-[11px]">⌘K</kbd>
            </div>
            {nav.map(({ group, items }) => (
                <div key={group ?? ''} className="flex flex-col gap-0.5">
                    {group && (
                        <div className="px-2 pt-3.5 pb-1 text-xs leading-4 font-semibold tracking-[.01em] text-side-muted">
                            {group}
                        </div>
                    )}
                    {items.map(({ icon, label, badge }) => (
                        <div
                            key={label}
                            className={`flex min-h-[34px] items-center gap-[9px] rounded-control py-1 pr-2 pl-[5px] font-semibold ${icon === 'overview' ? 'bg-side-active text-side-active-ink' : ''}`}
                        >
                            <span
                                className={`seed size-6 flex-none bg-(--section) p-[4.5px] text-bubble-ink ${icon === 'overview' ? '-rotate-12' : ''}`}
                                style={{ '--section': `var(--section-${icon})` } as React.CSSProperties}
                            >
                                <Icon name={icon} className="size-full" />
                            </span>
                            {label}
                            {badge && <CountBadge count={badge} tone="urgent" className="ml-auto" />}
                        </div>
                    ))}
                </div>
            ))}
            <div className="mt-auto flex items-center gap-2 border-t border-side-line px-2 pt-2.5 pb-0.5">
                <Avatar name="Maya Lindqvist" size="size-7 text-[11px]" tone="bg-honey" />
                Maya
                <span className="ml-auto grid size-[34px] place-items-center rounded-full border border-side-line text-side-muted">
                    <Icon name="moon" className="size-[17px]" />
                </span>
            </div>
        </aside>
    );
}

function CardLink({ children }: { children: string }) {
    return <span className="ml-1 text-ui font-semibold whitespace-nowrap text-accent">{children}</span>;
}

function Unanswered() {
    return (
        <Card title="Oldest unanswered" actions={<CardLink>Go to inbox</CardLink>} flush>
            {unanswered.map(({ name, wait, subject, assigned }) => (
                <div key={name} className="flex items-center gap-3 border-b border-line px-3.5 py-3 last:border-b-0">
                    <Avatar name={name} />
                    <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-x-1.5">
                            <b className="text-ui">{name}</b>
                            <span className="text-xs text-ink-muted">in Support</span>
                            <span className="rounded-full bg-warn-bg px-2 text-xs font-semibold text-warn">
                                no reply {wait}
                            </span>
                        </span>
                        <small className="block truncate text-xs text-ink-muted">{subject}</small>
                    </span>
                    <span className="flex gap-1.5">
                        {(assigned ? ['Reply', 'Close'] : ['Assign to me', 'Reply', 'Close']).map((label) => (
                            <Button key={label} variant="secondary" size="sm">
                                {label}
                            </Button>
                        ))}
                    </span>
                </div>
            ))}
        </Card>
    );
}

function SendingNow() {
    return (
        <Card
            title="Sending now"
            actions={
                <>
                    <CardLink>View campaign</CardLink>
                    <Button variant="secondary">❚❚ Pause</Button>
                </>
            }
            flush
        >
            <div className="flex flex-col gap-2 border-b border-line px-3.5 py-3">
                <div className="flex items-center gap-2">
                    <span className="size-2 rounded-full bg-ok" />
                    <span className="font-semibold">2026 in review</span>
                    <span className="text-ink-muted">to Product updates</span>
                    <b className="ml-auto font-display text-[22px] tabular-nums">74%</b>
                </div>
                <ProgressBar percent={74} striped />
                <div className="flex text-ui text-ink-muted tabular-nums">
                    9,234 of 12,480
                    <span className="ml-auto">5/s · ETA 11 min</span>
                </div>
            </div>
            <div className="flex flex-col gap-2 px-3.5 py-3">
                <p className="m-0 text-xs font-semibold text-ink-muted">So far, of 9,206 delivered</p>
                {engagement.map(({ label, count, share }) => (
                    <div key={label} className="grid grid-cols-[90px_1fr_auto] items-center gap-3 text-ui">
                        {label}
                        <span className="h-1.5 overflow-hidden rounded-full bg-fill">
                            <span className="block h-full rounded-full bg-ink/25" style={{ width: share }} />
                        </span>
                        <span className="text-right tabular-nums">
                            <b>{number(count)}</b> <span className="font-mono text-xs text-ink-muted">{share}</span>
                        </span>
                    </div>
                ))}
            </div>
        </Card>
    );
}

function Regions() {
    return (
        <Card
            title="Regions"
            actions={
                <>
                    <CardLink>Add region</CardLink>
                    <CardLink>Manage</CardLink>
                </>
            }
            flush
        >
            {regions.map(({ name, sent, max, rate }) => (
                <div key={name} className="flex flex-col gap-2 border-b border-line px-3.5 py-3 last:border-b-0">
                    <div className="flex items-center gap-2">
                        <code className="font-mono text-ui">{name}</code>
                        <RegionStatus status="production" />
                        <span className="ml-auto font-mono text-ui text-ink-muted tabular-nums">
                            {number(sent)} / {number(max)}
                        </span>
                    </div>
                    <Meter used={sent} max={max} />
                    <small className="text-xs text-ink-muted">Sent today · up to {rate} emails a second</small>
                </div>
            ))}
        </Card>
    );
}

function LatestEvents() {
    return (
        <Card title="Latest events" actions={<CardLink>All events</CardLink>} flush>
            {events.map(({ type, recipient }) => (
                <div
                    key={type + recipient}
                    className="grid grid-cols-[48px_110px_minmax(0,1fr)] items-center gap-2 border-b border-line px-3.5 py-2.5 text-ui last:border-b-0"
                >
                    <span className="text-ink-muted tabular-nums">18:28</span>
                    <EventDot type={type} />
                    <span className="truncate">{recipient}</span>
                </div>
            ))}
        </Card>
    );
}
