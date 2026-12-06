import { Link, router, usePage } from '@inertiajs/react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import EventPill from '@/components/EventPill';
import Pill from '@/components/Pill';
import RegionStatus from '@/components/RegionStatus';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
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

interface Stats {
    sent: number;
    sent_before: number;
    delivered: number;
    bounced: number;
    complained: number;
}

interface Props {
    connection: AwsConnection | null;
    regions: Region[];
    problems: string[];
    identities: Identity[];
    stats: Stats;
    latest_events: { id: string; event_type: string; recipient: string; occurred_at: string }[];
    failing_webhooks: { url: string; waiting: number }[];
    sending: SendingNow[];
}

interface SendingNow {
    id: string;
    name: string;
    status: 'sending' | 'paused';
    total: number;
    sent: number;
    failed: number;
    rate: number;
    remaining: number;
}

interface Need {
    tone: 'warn' | 'info' | 'bad';
    title: string;
    detail: string;
    action?: { label: string; href: string };
}

const statusPills = {
    provisioning: { pill: 'checking', label: 'Setting up' },
    review: { pill: 'review', label: 'Under review' },
    failed: { pill: 'failed', label: 'Failed' },
} as const;

export default function Dashboard({
    connection,
    regions,
    problems,
    identities,
    stats,
    latest_events,
    failing_webhooks,
    sending,
}: Props) {
    const { user } = usePage().props;
    const workspace = useWorkspace();
    const needs = [
        ...needsOf(workspace, connection, regions, problems, identities),
        ...failing_webhooks.map((webhook): Need => ({
            tone: 'bad',
            title: `Webhook to ${new URL(webhook.url).host} is failing`,
            detail: `${webhook.waiting} ${webhook.waiting === 1 ? 'delivery' : 'deliveries'} didn’t go through today`,
            action: { label: 'Retry', href: `${workspace.base}/webhooks` },
        })),
    ];
    const active = regions.filter((region) => region.status === 'active');

    return (
        <AppLayout title="Overview">
            <PageHeader
                title={`${greeting()}, ${user?.name.split(' ')[0]}`}
                description={`${needs.length ? `${needs.length} thing${needs.length > 1 ? 's need' : ' needs'} you` : 'Nothing needs you'}${sending.length ? ` · ${sending.length} campaign${sending.length > 1 ? 's' : ''} sending` : ''} · ${regions.length} region${regions.length === 1 ? '' : 's'}`}
                actions={
                    active.length > 0 && (
                        <ButtonLink href={`${workspace.base}/identities?add=domain`}>Add sender</ButtonLink>
                    )
                }
            />

            <div className="mb-3 grid grid-cols-2 gap-2 lg:grid-cols-4">
                <Stat tint="bg-tint-1" label="Sent, last 24 h" value={number(stats.sent)} note={trend(stats)} />
                <Stat tint="bg-tint-2" label="Delivered" value={percent(stats.delivered, stats.sent)} />
                <Stat tint="bg-tint-3" label="Bounce rate" value={percent(stats.bounced, stats.sent)}>
                    <Threshold rate={rate(stats.bounced, stats.sent)} review={0.05} />
                    <small className="mt-[3px] block text-[11px] text-tint-ink">AWS reviews at 5%</small>
                </Stat>
                <Stat tint="bg-tint-4" label="Complaint rate" value={percent(stats.complained, stats.sent, 3)}>
                    <Threshold rate={rate(stats.complained, stats.sent)} review={0.001} />
                    <small className="mt-[3px] block text-[11px] text-tint-ink">AWS reviews at 0.1%</small>
                </Stat>
            </div>

            <div className="grid items-start gap-3 xl:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
                <div className="flex flex-col gap-3">
                    <Card
                        title={
                            <>
                                Needs you <Pill tone={needs.length ? 'warn' : 'ok'}>{needs.length || 'All clear'}</Pill>
                            </>
                        }
                        flush
                    >
                        {needs.map((need) => (
                            <NeedRow key={need.title} need={need} />
                        ))}
                        {needs.length === 0 && (
                            <p className="m-0 px-3.5 py-4 text-ink-muted">Nothing needs you. Nice.</p>
                        )}
                    </Card>

                    {sending.length > 0 && <SendingNowCard campaigns={sending} />}

                    <Card
                        title="Latest events"
                        actions={
                            <Link href={`${workspace.base}/events`} className="text-[13px] font-semibold no-underline">
                                All events
                            </Link>
                        }
                        flush
                    >
                        <table className="data-table">
                            <tbody>
                                {latest_events.map((event) => (
                                    <tr key={event.id}>
                                        <td className="whitespace-nowrap text-ink-muted">{time(event.occurred_at)}</td>
                                        <td>
                                            <EventPill type={event.event_type} />
                                        </td>
                                        <td>{event.recipient}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                        {latest_events.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No events yet.</p>}
                    </Card>
                </div>

                <Card title="Regions" flush>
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
                                    <td className="w-[30%] max-sm:hidden">
                                        <Meter used={region.sent_24h} max={region.max_24h} />
                                    </td>
                                    <td className="text-right text-[12.5px] whitespace-nowrap text-ink-muted tabular-nums">
                                        {number(region.sent_24h)} / {number(region.max_24h)}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                    {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions yet.</p>}
                </Card>
            </div>
        </AppLayout>
    );
}

function needsOf(
    workspace: ReturnType<typeof useWorkspace>,
    connection: AwsConnection | null,
    regions: Region[],
    problems: string[],
    identities: Identity[],
): Need[] {
    const { base } = workspace;
    const log = connection && { label: 'View log', href: `${base}/aws-connections/${connection.id}` };
    const setup: Need[] = [];

    if (workspace.mode === 'tenant' && regions.length === 0) {
        setup.push({
            tone: 'info',
            title: 'Your sending is being set up',
            detail: 'You can add senders once it finishes.',
        });
    } else if (workspace.mode === 'byo' && !connection) {
        setup.push({
            tone: 'warn',
            title: 'Connect your AWS account',
            detail: 'Sesame sets up SES in your own account. It takes a few minutes.',
            action: { label: 'Start', href: `${base}/aws-connections/create` },
        });
    } else if (connection?.status === 'failed') {
        setup.push({
            tone: 'bad',
            title: 'Sesame couldn’t verify your AWS access',
            detail: connection.last_error ?? 'Check the role or keys and try again.',
            action: { label: 'Try again', href: `${base}/aws-connections/create` },
        });
    } else if (problems.length > 0 && log) {
        setup.push({
            tone: 'bad',
            title: 'Some regions couldn’t be set up',
            detail: problems.join(' · '),
            action: log,
        });
    } else if (log && (regions.length === 0 || regions.some((region) => region.status === 'provisioning'))) {
        setup.push({
            tone: 'info',
            title: 'Setting up SES in your account',
            detail: 'Creating event delivery and configuration sets in each region.',
            action: { ...log, label: 'View progress' },
        });
    }

    const senders = identities
        .filter((identity) => identity.status !== 'verified')
        .map((identity): Need => {
            const action = { label: 'Open', href: `${base}/identities/${identity.id}` };

            if (identity.status === 'failed') {
                return {
                    tone: 'bad',
                    title: `${identity.name} couldn’t be verified`,
                    detail: identity.last_error ?? 'Check it and try again.',
                    action,
                };
            }

            return identity.kind === 'domain'
                ? {
                      tone: 'warn',
                      title: `Publish DNS for ${identity.name}`,
                      detail: 'Sesame checks for the records automatically.',
                      action: { ...action, label: 'Add records' },
                  }
                : {
                      tone: 'warn',
                      title: `Click the link sent to ${identity.name}`,
                      detail: 'AWS emailed a verification link. It expires after 24 hours.',
                      action,
                  };
        });

    const access = regions.flatMap((region): Need[] => {
        const action = { label: 'Request access', href: `${base}/settings/aws` };

        if (region.status !== 'active' || workspace.mode !== 'byo') {
            return [];
        }
        if (region.access === 'sandbox') {
            return [
                {
                    tone: 'warn',
                    title: `${region.region} is still in the sandbox`,
                    detail: `${number(region.max_24h)} emails a day, verified recipients only`,
                    action,
                },
            ];
        }
        if (region.access === 'review') {
            return [
                {
                    tone: 'info',
                    title: `${region.region} production access is under review`,
                    detail: 'AWS usually answers within a day.',
                    action: { ...action, label: 'View' },
                },
            ];
        }

        return [];
    });

    return [...setup, ...senders, ...access];
}

const seeds = {
    warn: 'bg-warn-seed text-warn-seed-ink',
    info: 'bg-info-seed text-info-seed-ink',
    bad: 'bg-bad-seed text-bad-seed-ink',
};

const glyphs = { warn: '!', info: 'i', bad: '↻' };

function NeedRow({ need }: { need: Need }) {
    const body = (
        <>
            <span
                className={`seed grid h-7 w-[22px] flex-none -rotate-[14deg] place-items-center font-display text-xs font-extrabold ${seeds[need.tone]}`}
            >
                <span className="rotate-[14deg]">{glyphs[need.tone]}</span>
            </span>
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
    const row = 'group flex min-h-11 items-center gap-2.5 border-b border-line px-3 py-[7px] text-ink last:border-b-0';

    return need.action ? (
        <Link href={need.action.href} className={`${row} no-underline hover:bg-fill hover:no-underline`}>
            {body}
        </Link>
    ) : (
        <div className={row}>{body}</div>
    );
}

function Stat({
    tint,
    label,
    value,
    note,
    children,
}: {
    tint: string;
    label: string;
    value: string;
    note?: string;
    children?: React.ReactNode;
}) {
    return (
        <div className={`rounded-xl px-3 pt-[9px] pb-2.5 ${tint}`}>
            <small className="block text-xs text-tint-ink">{label}</small>
            <b className="font-display text-[22px] leading-tight font-extrabold tracking-[-0.03em] tabular-nums">
                {value}
            </b>
            {note && <em className="ml-1.5 text-xs font-semibold text-ok not-italic">{note}</em>}
            {children}
        </div>
    );
}

function Meter({ used, max }: { used: number; max: number }) {
    return (
        <div className="mt-[5px] h-[5px] overflow-hidden rounded-full bg-ink/10">
            <div
                className="h-full rounded-full bg-ink/75"
                style={{ width: `${max ? Math.max(2, (used / max) * 100) : 0}%` }}
            />
        </div>
    );
}

/** A rate on a bar that ends at twice the level where AWS starts a review, with a mark at that level. */
function Threshold({ rate, review }: { rate: number; review: number }) {
    return (
        <div className="relative mt-[5px] h-1 rounded-full bg-ink/10">
            <div
                className={`h-full rounded-full ${rate >= review ? 'bg-bad' : 'bg-ok'}`}
                style={{ width: `${Math.min(100, (rate / (review * 2)) * 100)}%` }}
            />
            <span className="absolute -top-[3px] -bottom-[3px] left-1/2 w-0.5 bg-bad" />
        </div>
    );
}

function rate(count: number, of: number) {
    return of ? count / of : 0;
}

function percent(count: number, of: number, digits = 1) {
    return of ? `${(rate(count, of) * 100).toFixed(digits)}%` : '—';
}

function trend({ sent, sent_before }: Stats) {
    if (!sent_before) {
        return undefined;
    }
    const change = Math.round(((sent - sent_before) / sent_before) * 100);

    return `${change >= 0 ? '+' : ''}${change}%`;
}

const timeFormat = new Intl.DateTimeFormat('en', { hour: '2-digit', minute: '2-digit' });

function time(value: string) {
    return timeFormat.format(new Date(value));
}

function greeting() {
    const hour = new Date().getHours();

    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}

function SendingNowCard({ campaigns }: { campaigns: SendingNow[] }) {
    const { base } = useWorkspace();

    return (
        <Card title="Sending now" flush>
            {campaigns.map((campaign) => {
                const path = `${base}/campaigns/${campaign.id}`;
                const done = campaign.total - campaign.remaining;
                const minutes = Math.ceil(campaign.remaining / campaign.rate / 60);

                return (
                    <div
                        key={campaign.id}
                        className="flex flex-col gap-2 border-b border-line px-3.5 py-3 last:border-0"
                    >
                        <div className="flex items-center gap-2">
                            <Link href={path} className="font-semibold">
                                {campaign.name}
                            </Link>
                            <Pill status={campaign.status}>{campaign.status}</Pill>
                            <span className="ml-auto">
                                {campaign.status === 'paused' ? (
                                    <Button
                                        variant="secondary"
                                        onClick={() => router.delete(`${path}/pause`, { preserveScroll: true })}
                                    >
                                        Resume
                                    </Button>
                                ) : (
                                    <Button
                                        variant="secondary"
                                        onClick={() => router.post(`${path}/pause`, {}, { preserveScroll: true })}
                                    >
                                        Pause
                                    </Button>
                                )}
                            </span>
                        </div>
                        <Meter used={done} max={campaign.total} />
                        <span className="text-[12.5px] text-ink-muted tabular-nums">
                            {number(campaign.sent)} of {number(campaign.total)} sent
                            {campaign.failed > 0 && ` · ${number(campaign.failed)} failed`} · {campaign.rate}/s
                            {campaign.status === 'sending' && campaign.remaining > 0 && ` · about ${minutes} min left`}
                        </span>
                    </div>
                );
            })}
        </Card>
    );
}
