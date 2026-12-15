import { router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { CardLinks, RegionsCard, type SendingNow, SendingNowCard } from '@/components/DashboardCards';
import { EventDot } from '@/components/EventPill';
import { NeedRow } from '@/components/Needs';
import { Limit, Stat, type Stats, countChange, percent, rate, rateChange, ratios } from '@/components/Stats';
import { BillingStatus } from '@/components/billing/BillingBanner';
import { conversationHref } from '@/components/inboxes/ConversationPane';
import Button, { ButtonLink } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Icon, { type IconName } from '@/components/ui/Icon';
import PageHeader from '@/components/ui/PageHeader';
import { Avatar, Counted } from '@/components/ui/primitives';
import AppLayout from '@/layouts/AppLayout';
import { type DashboardInboxSummary, type DashboardNeedsInput, needsOf } from '@/lib/dashboardNeeds';
import { clock, number, since } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { InboxKind } from '@/types';
import { Link } from '@inertiajs/react';

interface Unanswered {
    id: string;
    inbox_id: string;
    inbox: string;
    kind: InboxKind;
    number: number;
    subject: string;
    customer_name: string | null;
    customer_email: string;
    assignee_id: string | null;
    last_message_at: string;
}

interface Props extends DashboardNeedsInput {
    inboxes: DashboardInboxSummary[];
    unanswered: Unanswered[];
    stats: Stats;
    latest_events: { id: string; event_type: string; recipient: string; email: string | null; occurred_at: string }[];
    sending: SendingNow[];
    can_manage_billing: boolean;
}

function greetingForHour(hour: number) {
    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}

function useGreeting() {
    const [label, setLabel] = useState('Welcome');

    useEffect(() => {
        setLabel(greetingForHour(new Date().getHours()));
    }, []);

    return label;
}

export default function Dashboard(props: Props) {
    const { regions, stats, latest_events, sending, first_run, billing, can_manage_billing, unanswered } = props;
    const { user } = usePage().props;
    const workspace = useWorkspace();
    const greeting = useGreeting();
    const needs = needsOf(workspace, props);
    const count = needs.length;
    const ready = regions.some((region) => region.status === 'ready');
    const starting = first_run && ready ? needs.filter((need) => need.icon).length : 0;

    return (
        <AppLayout title="Overview">
            <PageHeader
                title={`${greeting}, ${user?.name.split(' ')[0]}`}
                description={
                    starting > 0
                        ? `AWS connected · ${starting} thing${starting > 1 ? 's' : ''} before your first send`
                        : [
                              count ? `${count} thing${count > 1 ? 's need' : ' needs'} you` : 'Nothing needs you',
                              unanswered.length > 0 &&
                                  `${unanswered.length} conversation${unanswered.length > 1 ? 's' : ''} unanswered`,
                              sending.length > 0 &&
                                  `${sending.length} campaign${sending.length > 1 ? 's' : ''} sending`,
                              `${regions.length} region${regions.length === 1 ? '' : 's'}`,
                          ]
                              .filter(Boolean)
                              .join(' · ')
                }
                actions={
                    ready &&
                    (first_run ? (
                        <ButtonLink href={`${workspace.base}/identities?add=domain`}>Add domain</ButtonLink>
                    ) : (
                        <ButtonLink href={`${workspace.base}/campaigns?new=1`}>New campaign</ButtonLink>
                    ))
                }
            />

            <div className="mb-3 grid grid-cols-2 gap-2 lg:grid-cols-4">
                <Stat
                    label="Sent"
                    value={number(stats.sent.total)}
                    change={countChange(stats.sent)}
                    series={stats.sent.hourly}
                    note={stats.sent.before ? `${number(stats.sent.before)} the day before` : undefined}
                />
                <Stat
                    label="Delivered"
                    value={percent(stats.delivered.total, stats.sent.total)}
                    change={rateChange(stats.delivered, stats.sent)}
                    series={ratios(stats.delivered, stats.sent)}
                    note={
                        stats.sent.total ? `${number(stats.delivered.total)} of ${number(stats.sent.total)}` : undefined
                    }
                />
                <Stat
                    label="Bounce rate"
                    value={percent(stats.bounced.total, stats.sent.total)}
                    change={rateChange(stats.bounced, stats.sent, true)}
                    series={ratios(stats.bounced, stats.sent)}
                >
                    <Limit rate={rate(stats.bounced.total, stats.sent.total)} limit={0.05} label="5%" />
                </Stat>
                <Stat
                    label="Complaint rate"
                    value={percent(stats.complained.total, stats.sent.total, 3)}
                    change={rateChange(stats.complained, stats.sent, true)}
                    series={ratios(stats.complained, stats.sent)}
                >
                    <Limit rate={rate(stats.complained.total, stats.sent.total)} limit={0.001} label="0.1%" />
                </Stat>
            </div>

            <div className="grid items-start gap-3 xl:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
                <div className="flex flex-col gap-3">
                    {billing && <BillingStatus billing={billing} canManage={can_manage_billing} />}

                    <Card title={<Counted count={count}>Needs you</Counted>} flush>
                        {needs.map((need) => (
                            <NeedRow key={need.title} need={need} buttons />
                        ))}
                        {count === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing needs you. Nice.</p>}
                    </Card>

                    {unanswered.length > 0 && <UnansweredCard conversations={unanswered} />}
                </div>

                <div className="flex flex-col gap-3">
                    {sending.map((campaign) => (
                        <SendingNowCard key={campaign.id} campaign={campaign} />
                    ))}
                    <RegionsCard regions={regions} firstRun={first_run} />
                    <LatestEvents events={latest_events} />
                    {ready && <Shortcuts />}
                </div>
            </div>
        </AppLayout>
    );
}

function UnansweredCard({ conversations }: { conversations: Unanswered[] }) {
    const { base, locked } = useWorkspace();
    const readOnly = locked.includes('mailboxes');
    const me = usePage().props.user?.id ?? '';

    return (
        <Card
            title="Oldest unanswered"
            actions={<CardLinks links={[{ label: 'Go to inbox', href: `${base}/inboxes` }]} />}
            flush
        >
            {conversations.map((conversation) => {
                const path = `${base}/conversations/${conversation.id}`;
                const support = conversation.kind === 'support';
                const name = conversation.customer_name ?? conversation.customer_email;

                return (
                    <div
                        key={conversation.id}
                        className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line px-3.5 py-3 last:border-b-0"
                    >
                        <Avatar name={name} />
                        <span className="min-w-0 flex-1">
                            <span className="flex flex-wrap items-center gap-x-1.5">
                                <b className="text-ui">{name}</b>
                                <span className="text-xs text-ink-muted">in {conversation.inbox}</span>
                                <span className="rounded-full bg-warn-bg px-2 text-xs font-semibold text-warn">
                                    no reply {since(conversation.last_message_at)}
                                </span>
                            </span>
                            <small className="block truncate text-xs text-ink-muted">
                                {support && `#${conversation.number} · `}
                                {conversation.subject}
                            </small>
                        </span>
                        <span className="flex gap-1.5">
                            {support && conversation.assignee_id !== me && (
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    disabled={readOnly}
                                    title={readOnly ? 'Inbox is read-only without the Inbox add-on' : undefined}
                                    onClick={() => router.put(path, { assignee_id: me }, { preserveScroll: true })}
                                >
                                    Assign to me
                                </Button>
                            )}
                            <ButtonLink href={conversationHref(base, conversation)} variant="secondary" size="sm">
                                Reply
                            </ButtonLink>
                            <Button
                                variant="secondary"
                                size="sm"
                                disabled={readOnly}
                                title={readOnly ? 'Inbox is read-only without the Inbox add-on' : undefined}
                                onClick={() => router.put(path, { status: 'closed' }, { preserveScroll: true })}
                            >
                                {support ? 'Close' : 'Archive'}
                            </Button>
                        </span>
                    </div>
                );
            })}
        </Card>
    );
}

function LatestEvents({ events }: { events: Props['latest_events'] }) {
    const { base } = useWorkspace();

    return (
        <Card
            title="Latest events"
            actions={<CardLinks links={[{ label: 'All events', href: `${base}/events` }]} />}
            flush
        >
            {events.slice(0, 3).map((event) => (
                <div
                    key={event.id}
                    className="grid grid-cols-[48px_110px_minmax(0,1fr)] items-center gap-2 border-b border-line px-3.5 py-2.5 text-ui last:border-b-0"
                >
                    <span className="text-ink-muted tabular-nums">{clock(event.occurred_at)}</span>
                    <EventDot type={event.event_type} />
                    <span className="truncate">{event.recipient}</span>
                </div>
            ))}
            {events.length === 0 && (
                <p className="m-0 px-3.5 py-4 text-ui text-ink-muted">
                    Sends, deliveries, bounces and complaints show up here as they happen.
                </p>
            )}
        </Card>
    );
}

function Shortcuts() {
    const { base, locked } = useWorkspace();
    const shortcuts: { icon: IconName; label: string; href: string }[] = [
        { icon: 'senders', label: 'Add address', href: `${base}/identities?add=address` },
        ...(locked.includes('mailboxes')
            ? []
            : [{ icon: 'inbox' as const, label: 'Create inbox', href: `${base}/inboxes?add=1` }]),
        { icon: 'templates', label: 'New template', href: `${base}/templates?new=1` },
        { icon: 'developers', label: 'API docs', href: '/docs/api' },
    ];

    return (
        <Card title="Shortcuts" actions={<span className="font-mono text-xs text-ink-muted">⌘K for more</span>}>
            <div className="grid grid-cols-2 gap-2">
                {shortcuts.map((shortcut) => (
                    <Link
                        key={shortcut.label}
                        href={shortcut.href}
                        className="flex items-center gap-2 rounded-control border border-line bg-surface px-2.5 py-2 text-ui font-semibold text-ink no-underline shadow-card hover:bg-fill hover:no-underline"
                    >
                        <span
                            className="grid size-6 flex-none place-items-center rounded-full bg-(--section) text-bubble-ink"
                            style={{ '--section': `var(--section-${shortcut.icon})` } as React.CSSProperties}
                        >
                            <Icon name={shortcut.icon} className="size-3.5" />
                        </span>
                        {shortcut.label}
                    </Link>
                ))}
            </div>
        </Card>
    );
}
