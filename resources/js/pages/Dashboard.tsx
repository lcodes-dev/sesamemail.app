import { Link, router, usePage } from '@inertiajs/react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import { EventDot } from '@/components/EventPill';
import Icon, { type IconName } from '@/components/Icon';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import RegionStatus from '@/components/RegionStatus';
import AppLayout from '@/layouts/AppLayout';
import { clock, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { AwsConnection, ConnectionRegion, Identity } from '@/types';

interface Region {
    region: string;
    status: 'provisioning' | 'active' | 'review' | 'failed';
    access: ConnectionRegion['status'];
    max_24h: number;
    max_rate: number;
    sent_24h: number;
    error: string | null;
}

interface Metric {
    total: number;
    before: number;
    hourly: number[];
}

interface Stats {
    sent: Metric;
    delivered: Metric;
    bounced: Metric;
    complained: Metric;
}

interface SendingNow {
    id: string;
    name: string;
    list_name: string;
    status: 'sending' | 'paused';
    total: number;
    sent: number;
    failed: number;
    rate: number;
    remaining: number;
    delivered: number;
    opened: number;
    clicked: number;
    unsubscribed: number;
}

interface Props {
    connection: AwsConnection | null;
    regions: Region[];
    problems: string[];
    identities: Identity[];
    stats: Stats;
    latest_events: { id: string; event_type: string; recipient: string; email: string | null; occurred_at: string }[];
    failing_webhooks: { id: string; url: string; waiting: number; last_code: number | null }[];
    sending: SendingNow[];
    ai_drafts: { id: string; name: string; app: string | null; issues: number }[];
    first_run: boolean;
    has_templates: boolean;
    has_keys: boolean;
}

type Tone = 'bad' | 'warn' | 'info';

interface Need {
    tone: Tone;
    title: string;
    detail: string;
    action?: { label: string; href: string };
    icon?: IconName;
}

const statusPills = {
    provisioning: { pill: 'checking', label: 'Setting up' },
    review: { pill: 'review', label: 'Under review' },
    failed: { pill: 'failed', label: 'Failed' },
} as const;

const severity: Record<Tone, number> = { bad: 0, warn: 1, info: 2 };

export default function Dashboard(props: Props) {
    const { regions, stats, latest_events, failing_webhooks, sending, first_run } = props;
    const { user } = usePage().props;
    const workspace = useWorkspace();
    const needs = needsOf(workspace, props).sort((a, b) => severity[a.tone] - severity[b.tone]);
    const count = failing_webhooks.length + needs.length;
    const ready = regions.some((region) => region.status === 'active');
    const starting = first_run && ready ? needs.filter((need) => need.icon).length : 0;

    return (
        <AppLayout title="Overview">
            <PageHeader
                title={`${greeting()}, ${user?.name.split(' ')[0]}`}
                description={
                    starting > 0
                        ? `${workspace.mode === 'byo' ? 'AWS connected' : 'Ready to send'} · ${starting} thing${starting > 1 ? 's' : ''} before your first send`
                        : [
                              count ? `${count} thing${count > 1 ? 's need' : ' needs'} you` : 'Nothing needs you',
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
                        <ButtonLink href={`${workspace.base}/identities?add=domain`}>Add sender</ButtonLink>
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
                    <Card title={<Counted count={count}>Needs you</Counted>} flush>
                        {failing_webhooks.map((webhook) => (
                            <FailingWebhook key={webhook.id} webhook={webhook} />
                        ))}
                        {needs.map((need) => (
                            <NeedRow key={need.title} need={need} />
                        ))}
                        {count === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing needs you. Nice.</p>}
                    </Card>

                    <Card
                        title="Latest events"
                        actions={
                            <Link href={`${workspace.base}/events`} className="text-[13px] font-semibold no-underline">
                                All events
                            </Link>
                        }
                        flush
                    >
                        {latest_events.length > 0 ? (
                            <table className="data-table">
                                <thead>
                                    <tr>
                                        <th>Time</th>
                                        <th>Event</th>
                                        <th>Recipient</th>
                                        <th className="max-sm:hidden">Email</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {latest_events.map((event) => (
                                        <tr key={event.id}>
                                            <td className="text-ink-muted tabular-nums">{clock(event.occurred_at)}</td>
                                            <td>
                                                <EventDot type={event.event_type} />
                                            </td>
                                            <td className="break-all">{event.recipient}</td>
                                            <td className="text-ink-muted max-sm:hidden">
                                                {event.email ?? 'API send'}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        ) : (
                            <div className="px-3.5 py-6 text-center">
                                <b>Nothing sent yet</b>
                                <p className="mt-1 mb-0 text-[13px] text-ink-muted">
                                    Sends, deliveries, bounces and complaints show up here as they happen.
                                </p>
                            </div>
                        )}
                    </Card>
                </div>

                <div className="flex flex-col gap-3">
                    {sending.map((campaign) => (
                        <SendingNowCard key={campaign.id} campaign={campaign} />
                    ))}
                    <RegionsCard regions={regions} firstRun={first_run} />
                </div>
            </div>
        </AppLayout>
    );
}

function needsOf(workspace: ReturnType<typeof useWorkspace>, props: Props): Need[] {
    const { connection, regions, problems, identities, ai_drafts, first_run, has_templates, has_keys } = props;
    const { base } = workspace;
    const log = connection && { label: 'View progress', href: `${base}/aws-connections/${connection.id}` };
    const needs: Need[] = [];

    if (workspace.mode === 'tenant' && regions.length === 0) {
        needs.push({
            tone: 'info',
            title: 'Your sending is being set up',
            detail: 'You can add senders once it finishes.',
        });
    } else if (workspace.mode === 'byo' && !connection) {
        needs.push({
            tone: 'warn',
            title: 'Choose how Sesame sends',
            detail: 'Connect your AWS account, or let Sesame manage sending.',
            action: { label: 'Start', href: `${base}/aws-connections/create` },
        });
    } else if (connection?.status === 'failed') {
        needs.push({
            tone: 'bad',
            title: 'Sesame couldn’t verify your AWS access',
            detail: connection.last_error ?? 'Check the role or keys and try again.',
            action: { label: 'Try again', href: `${base}/aws-connections/create` },
        });
    } else if (problems.length > 0 && log) {
        needs.push({
            tone: 'bad',
            title: 'Some regions couldn’t be set up',
            detail: problems.join(' · '),
            action: log,
        });
    } else if (log && (regions.length === 0 || regions.some((region) => region.status === 'provisioning'))) {
        needs.push({
            tone: 'info',
            title: 'Setting up SES in your account',
            detail: 'Creating event delivery and configuration sets in each region.',
            action: log,
        });
    }

    for (const identity of identities.filter((identity) => identity.status !== 'verified')) {
        const action = { label: 'Open', href: `${base}/identities/${identity.id}` };

        if (identity.status === 'failed') {
            needs.push({
                tone: 'bad',
                title: `${identity.name} couldn’t be verified`,
                detail: identity.last_error ?? 'Check it and try again.',
                action,
            });
        } else if (identity.kind === 'domain') {
            needs.push({
                tone: 'warn',
                title: `Publish DNS for ${identity.name}`,
                detail: 'Sesame checks for the records automatically.',
                action: { ...action, label: 'Add records' },
            });
        } else {
            needs.push({
                tone: 'warn',
                title: `Click the link sent to ${identity.name}`,
                detail: 'AWS emailed a verification link. It expires after 24 hours.',
                action,
            });
        }
    }

    for (const region of regions) {
        if (region.status !== 'active' || workspace.mode !== 'byo') {
            continue;
        }
        const action = { label: 'Request access', href: `${base}/settings/aws` };
        if (region.access === 'sandbox') {
            needs.push({
                tone: 'warn',
                title: `${region.region} is still in the sandbox`,
                detail: `${number(region.max_24h)} emails a day, verified recipients only`,
                action,
            });
        } else if (region.access === 'review') {
            needs.push({
                tone: 'info',
                title: `${region.region} production access is under review`,
                detail: 'AWS usually answers within a day.',
                action: { ...action, label: 'View' },
            });
        }
    }

    for (const draft of ai_drafts) {
        needs.push({
            tone: 'info',
            title: `${draft.name} has a new draft from ${draft.app ?? 'an AI app'}`,
            detail: draft.issues
                ? `${draft.issues} warning${draft.issues > 1 ? 's' : ''} to fix before approval`
                : 'Ready for you to approve',
            action: { label: 'Review', href: `${base}/templates/${draft.id}` },
        });
    }

    if (first_run && regions.some((region) => region.status === 'active')) {
        if (identities.length === 0) {
            needs.push({
                tone: 'warn',
                icon: 'senders',
                title: 'Add a domain to send from',
                detail: 'Verify it with three DNS records, then send as anyone@yourdomain',
                action: { label: 'Add domain', href: `${base}/identities?add=domain` },
            });
        }
        if (!has_templates) {
            needs.push({
                tone: 'info',
                icon: 'templates',
                title: 'Create your first template',
                detail: 'Write it once, fill in names and links when you send',
                action: { label: 'New template', href: `${base}/templates?new=1` },
            });
        }
        if (!has_keys) {
            needs.push({
                tone: 'info',
                icon: 'developers',
                title: 'Create an API key',
                detail: 'So your app can send through Sesame',
                action: { label: 'Create key', href: `${base}/developers?create=1` },
            });
        }
    }

    return needs;
}

const dots: Record<Tone, string> = { bad: 'bg-bad', warn: 'bg-warn', info: 'bg-ink-muted' };

function NeedRow({ need }: { need: Need }) {
    const body = (
        <>
            {need.icon ? (
                <span
                    className="grid size-7 flex-none place-items-center rounded-full bg-(--section)"
                    style={{ '--section': `var(--section-${need.icon})` } as React.CSSProperties}
                >
                    <Icon name={need.icon} className="size-4" />
                </span>
            ) : (
                <span className={`size-2 flex-none rounded-full ${dots[need.tone]}`} />
            )}
            <span className="min-w-0">
                <b className="block font-semibold">{need.title}</b>
                <small className="block text-xs text-ink-muted">{need.detail}</small>
            </span>
            {need.action && (
                <span className="ml-auto rounded-full bg-fill px-2.5 py-[3px] text-[12.5px] font-semibold whitespace-nowrap group-hover:bg-ink group-hover:text-page">
                    {need.action.label} →
                </span>
            )}
        </>
    );
    const row = 'group flex min-h-11 items-center gap-2.5 border-b border-line px-3.5 py-2 text-ink last:border-b-0';

    return need.action ? (
        <Link href={need.action.href} className={`${row} no-underline hover:bg-fill hover:no-underline`}>
            {body}
        </Link>
    ) : (
        <div className={row}>{body}</div>
    );
}

function FailingWebhook({ webhook }: { webhook: Props['failing_webhooks'][number] }) {
    const { base } = useWorkspace();
    const retry = () => router.post(`${base}/webhooks/${webhook.id}/retries`, {}, { preserveScroll: true });

    return (
        <div className="flex min-h-11 items-center gap-2.5 border-b border-line bg-bad-bg/50 px-3.5 py-2 last:border-b-0">
            <span className="size-2.5 flex-none rounded-full bg-bad ring-4 ring-bad/20" />
            <span className="min-w-0">
                <b className="block font-semibold text-bad">
                    Webhook to {new URL(webhook.url).host} is failing{' '}
                    <span className="ml-1 text-[11px] font-bold tracking-wide">URGENT</span>
                </b>
                <small className="block text-xs text-ink-muted">
                    {number(webhook.waiting)} {webhook.waiting === 1 ? 'delivery' : 'deliveries'} waiting
                    {webhook.last_code && ` · HTTP ${webhook.last_code}`}
                </small>
            </span>
            <button
                type="button"
                onClick={retry}
                className="ml-auto h-7 cursor-pointer rounded-full border-0 bg-ink px-3 text-[12.5px] font-semibold text-page"
            >
                Retry →
            </button>
        </div>
    );
}

function Counted({ count, children }: { count: number; children: string }) {
    return (
        <>
            {children}
            {count > 0 && (
                <span className="rounded-full bg-[#2e2025] px-[7px] text-[11px] leading-[18px] font-semibold text-[#ffd760]">
                    {count}
                </span>
            )}
        </>
    );
}

interface StatProps {
    label: string;
    value: string;
    change?: { text: string; good: boolean | null };
    series: number[];
    note?: string;
    children?: React.ReactNode;
}

function Stat({ label, value, change, series, note, children }: StatProps) {
    return (
        <div className="flex flex-col gap-1 rounded-xl bg-fill px-3 pt-2.5 pb-2.5">
            <div className="flex text-xs text-ink-muted">
                {label}
                <span className="ml-auto">24 h</span>
            </div>
            <div className="flex items-baseline gap-1.5">
                <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                    {value}
                </b>
                {change && (
                    <span
                        className={`text-xs font-semibold ${change.good === null ? 'text-ink-muted' : change.good ? 'text-ok' : 'text-bad'}`}
                    >
                        {change.text}
                    </span>
                )}
            </div>
            <Sparkline values={series} />
            {children ?? <small className="text-[11.5px] text-ink-muted">{note ?? ' '}</small>}
        </div>
    );
}

function Sparkline({ values }: { values: number[] }) {
    const max = Math.max(...values, 0);
    if (max === 0) {
        return <div className="h-6" />;
    }
    const points = values.map((value, index) => `${(index / (values.length - 1)) * 100},${24 - (value / max) * 20}`);

    return (
        <svg viewBox="0 0 100 24" preserveAspectRatio="none" className="h-6 w-full text-ink-muted" aria-hidden>
            <polygon points={`0,24 ${points.join(' ')} 100,24`} className="fill-current opacity-15" />
            <polyline
                points={points.join(' ')}
                fill="none"
                stroke="currentColor"
                strokeWidth="1.2"
                vectorEffect="non-scaling-stroke"
            />
        </svg>
    );
}

/** How close a rate is to the level where AWS steps in. */
function Limit({ rate, limit, label }: { rate: number; limit: number; label: string }) {
    const share = Math.min(1, rate / limit);

    return (
        <div className="flex items-center gap-2 text-[11.5px] text-ink-muted">
            <span className="h-1 w-12 flex-none overflow-hidden rounded-full bg-ink/10">
                <span
                    className={`block h-full rounded-full ${share >= 0.5 ? 'bg-bad' : 'bg-ok'}`}
                    style={{ width: `${Math.max(share * 100, 4)}%` }}
                />
            </span>
            {Math.round(share * 100)}% of AWS’s {label} limit
        </div>
    );
}

function SendingNowCard({ campaign }: { campaign: SendingNow }) {
    const { base } = useWorkspace();
    const path = `${base}/campaigns/${campaign.id}`;
    const done = campaign.total - campaign.remaining;
    const progress = campaign.total ? Math.round((done / campaign.total) * 100) : 0;
    const minutes = Math.ceil(campaign.remaining / campaign.rate / 60);
    const paused = campaign.status === 'paused';

    return (
        <Card
            title="Sending now"
            actions={
                <Button
                    variant="secondary"
                    onClick={() =>
                        paused
                            ? router.delete(`${path}/pause`, { preserveScroll: true })
                            : router.post(`${path}/pause`, {}, { preserveScroll: true })
                    }
                >
                    {paused ? '▶ Resume' : '❚❚ Pause'}
                </Button>
            }
            flush
        >
            <div className="flex flex-col gap-2 border-b border-line px-3.5 py-3">
                <div className="flex items-center gap-2">
                    <span className={`size-2 rounded-full ${paused ? 'bg-warn' : 'bg-ok'}`} />
                    <Link href={path} className="font-semibold text-ink">
                        {campaign.name}
                    </Link>
                    <span className="text-ink-muted">to {campaign.list_name}</span>
                    <b className="ml-auto font-display text-[22px] tabular-nums">{progress}%</b>
                </div>
                <div className="h-2 overflow-hidden rounded-full bg-fill">
                    <div
                        className={`h-full rounded-full bg-primary ${paused ? '' : 'bg-[repeating-linear-gradient(45deg,transparent_0_6px,rgba(255,255,255,.35)_6px_12px)]'}`}
                        style={{ width: `${Math.max(progress, 1)}%` }}
                    />
                </div>
                <div className="flex text-[12.5px] text-ink-muted tabular-nums">
                    {number(done)} of {number(campaign.total)}
                    {campaign.failed > 0 && ` · ${number(campaign.failed)} failed`}
                    <span className="ml-auto">
                        {paused ? 'Paused' : `${campaign.rate}/s`}
                        {!paused && campaign.remaining > 0 && ` · ETA ${minutes} min`}
                    </span>
                </div>
            </div>
            <div className="flex flex-col gap-2 px-3.5 py-3">
                <p className="m-0 text-xs font-semibold text-ink-muted">
                    So far, of {number(campaign.delivered)} delivered
                </p>
                <Engagement label="Opened" count={campaign.opened} of={campaign.delivered} />
                <Engagement label="Clicked" count={campaign.clicked} of={campaign.delivered} />
                <Engagement label="Unsubscribed" count={campaign.unsubscribed} of={campaign.delivered} />
            </div>
        </Card>
    );
}

function Engagement({ label, count, of }: { label: string; count: number; of: number }) {
    const share = rate(count, of);

    return (
        <div className="grid grid-cols-[90px_1fr_auto] items-center gap-3 text-[13px]">
            {label}
            <span className="h-1.5 overflow-hidden rounded-full bg-fill">
                <span className="block h-full rounded-full bg-ink/25" style={{ width: `${share * 100}%` }} />
            </span>
            <span className="text-right tabular-nums">
                <b>{number(count)}</b>{' '}
                <span className="font-mono text-xs text-ink-muted">{(share * 100).toFixed(share < 0.01 ? 2 : 1)}%</span>
            </span>
        </div>
    );
}

function RegionsCard({ regions, firstRun }: { regions: Region[]; firstRun: boolean }) {
    const { base, mode } = useWorkspace();
    const sandboxed = mode === 'byo' && regions.some((region) => region.access === 'sandbox');

    return (
        <Card
            title="Regions"
            actions={
                firstRun &&
                mode === 'byo' && <span className="text-[12.5px] text-ink-muted">Found in your AWS account</span>
            }
            flush
        >
            <table className="data-table">
                <tbody>
                    {regions.map((region) => (
                        <tr key={region.region}>
                            <td>
                                <code className="font-mono text-[12.5px]">{region.region}</code>
                            </td>
                            <td>
                                {region.status === 'active' ? (
                                    <RegionStatus status={region.access} />
                                ) : (
                                    <Pill status={statusPills[region.status].pill}>
                                        {statusPills[region.status].label}
                                    </Pill>
                                )}
                            </td>
                            <td className="text-right font-mono text-[12.5px] whitespace-nowrap text-ink-muted tabular-nums">
                                {number(region.sent_24h)} / {number(region.max_24h)}
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
            {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions yet.</p>}
            {sandboxed && (
                <div className="flex items-center border-t border-line px-3.5 py-2.5 text-[12.5px] text-ink-muted">
                    Sandbox sends to verified addresses only.
                    <Link href={`${base}/settings/aws`} className="ml-auto font-semibold">
                        Request access →
                    </Link>
                </div>
            )}
        </Card>
    );
}

function rate(count: number, of: number) {
    return of ? count / of : 0;
}

function percent(count: number, of: number, digits = 1) {
    return of ? `${(rate(count, of) * 100).toFixed(digits)}%` : '—';
}

function ratios(metric: Metric, of: Metric) {
    return metric.hourly.map((count, hour) => rate(count, of.hourly[hour]));
}

function countChange({ total, before }: Metric): StatProps['change'] {
    if (!before) {
        return undefined;
    }
    const change = Math.round(((total - before) / before) * 100);

    return change === 0
        ? { text: 'No change', good: null }
        : { text: `${change > 0 ? '+' : ''}${change}%`, good: change > 0 };
}

/** The change in a rate, in percentage points; for bounces and complaints, lower is better. */
function rateChange(metric: Metric, of: Metric, lowerIsBetter = false): StatProps['change'] {
    if (!of.total || !of.before) {
        return undefined;
    }
    const points = (rate(metric.total, of.total) - rate(metric.before, of.before)) * 100;
    if (Math.abs(points) < 0.005) {
        return { text: 'No change', good: null };
    }

    return lowerIsBetter
        ? { text: `${points > 0 ? '↑' : '↓'} ${Math.abs(points).toFixed(2)}%`, good: points < 0 }
        : { text: `${points > 0 ? '+' : '−'}${Math.abs(points).toFixed(1)}%`, good: points > 0 };
}

function greeting() {
    const hour = new Date().getHours();

    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}
