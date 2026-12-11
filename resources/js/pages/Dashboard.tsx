import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import Button, { ButtonLink } from '@/components/Button';
import Card from '@/components/Card';
import { conversationHref } from '@/components/ConversationPane';
import { EventDot } from '@/components/EventPill';
import Icon, { type IconName } from '@/components/Icon';
import PageHeader from '@/components/PageHeader';
import PlanPicker from '@/components/PlanPicker';
import ProgressBar from '@/components/ProgressBar';
import Pill from '@/components/Pill';
import RegionStatus from '@/components/RegionStatus';
import { Counted, type Need, NeedRow, type Tone } from '@/components/Needs';
import Meter from '@/components/Meter';
import { initials } from '@/components/Shell';
import { Limit, Stat, type Stats, countChange, percent, rate, rateChange, ratios } from '@/components/Stats';
import AppLayout from '@/layouts/AppLayout';
import { TRIAL_DAYS } from '@/lib/billing';
import { ago, clock, day, number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { AwsConnection, Billing, ConnectionRegion, Identity, InboxKind } from '@/types';

interface Region {
    region: string;
    status: ConnectionRegion['wiring_status'];
    access: ConnectionRegion['status'];
    max_24h: number;
    max_rate: number;
    sent_24h: number;
    error: string | null;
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

interface InboxSummary {
    id: string;
    name: string;
    receiving: boolean;
    open: number;
    unassigned: number;
    urgent: number;
    oldest_waiting: string | null;
}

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

interface Props {
    connection: AwsConnection | null;
    inboxes: InboxSummary[];
    unanswered: Unanswered[];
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
    billing: Billing | null;
    can_manage_billing: boolean;
    paused: string | null;
    can_resume: boolean;
}

const statusPills = {
    pending: { pill: 'checking', label: 'Setting up' },
    failed: { pill: 'failed', label: 'Failed' },
} as const;

const severity: Record<Tone, number> = { bad: 0, warn: 1, info: 2, ok: 3 };

export default function Dashboard(props: Props) {
    const { regions, stats, latest_events, failing_webhooks, sending, first_run, billing, can_manage_billing } = props;
    const { unanswered } = props;
    const { user } = usePage().props;
    const workspace = useWorkspace();
    const needs = needsOf(workspace, props).sort((a, b) => severity[a.tone] - severity[b.tone]);
    const count = failing_webhooks.length + needs.length;
    const ready = regions.some((region) => region.status === 'ready');
    const starting = first_run && ready ? needs.filter((need) => need.icon).length : 0;

    return (
        <AppLayout title="Overview">
            <PageHeader
                title={`${greeting()}, ${user?.name.split(' ')[0]}`}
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

            {billing?.trial?.ended && <TrialEnded billing={billing} canManage={can_manage_billing} />}

            <div className="grid items-start gap-3 xl:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
                <div className="flex flex-col gap-3">
                    {billing?.trial && !billing.trial.ended && (
                        <TrialBox billing={billing} canManage={can_manage_billing} />
                    )}

                    <Card title={<Counted count={count}>Needs you</Counted>} flush>
                        {failing_webhooks.map((webhook) => (
                            <FailingWebhook key={webhook.id} webhook={webhook} />
                        ))}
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

function TrialBox({ billing, canManage }: { billing: Billing; canManage: boolean }) {
    const [choosing, setChoosing] = useState(false);
    const trial = billing.trial!;
    const soon = trial.days_left <= 2;
    const used = TRIAL_DAYS - trial.days_left;
    const edge = soon ? 'border-warn-seed' : 'border-line';

    if (!canManage) {
        return (
            <p className="m-0 rounded-card border border-line bg-surface px-3.5 py-2.5 text-[13px] text-ink-muted shadow-card">
                Free trial, ends {day(trial.ends_at)}. Ask the workspace owner to choose a plan to keep sending.
            </p>
        );
    }

    return (
        <section
            className={`overflow-hidden rounded-card border shadow-card ${edge} ${soon ? 'bg-warn-bg' : 'bg-surface'}`}
        >
            <header className={`flex flex-wrap items-center gap-x-3 gap-y-1 border-b ${edge} px-3.5 py-2.5`}>
                <h2 className="m-0 text-[14.5px]">
                    {trial.days_left === 0
                        ? 'Trial ends today'
                        : `Free trial · ${trial.days_left} day${trial.days_left === 1 ? '' : 's'} left`}
                </h2>
                <span className="ml-auto text-[12.5px] text-ink-muted">Everything unlocked</span>
            </header>
            <div className="px-3.5 pt-3">
                <div className="flex justify-between text-[12.5px] text-ink-muted">
                    <span>
                        {used} of {TRIAL_DAYS} days
                    </span>
                    <span>Trial ends {day(trial.ends_at)}</span>
                </div>
                <div
                    className="mt-1.5 h-[5px] overflow-hidden rounded-full bg-fill"
                    role="progressbar"
                    aria-valuenow={used}
                    aria-valuemin={0}
                    aria-valuemax={TRIAL_DAYS}
                >
                    <span
                        className={`block h-full rounded-full ${soon ? 'bg-warn' : 'bg-ink/75'}`}
                        style={{ width: `${(used / TRIAL_DAYS) * 100}%` }}
                    />
                </div>
            </div>
            <footer className="flex items-center gap-3 px-3.5 py-3">
                <span className="text-[12.5px] text-ink-muted">AWS bills your sending directly.</span>
                <Button className="ml-auto" onClick={() => setChoosing(true)}>
                    Choose a plan
                </Button>
            </footer>
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

function TrialEnded({ billing, canManage }: { billing: Billing; canManage: boolean }) {
    const [choosing, setChoosing] = useState(false);

    return (
        <section className="mb-3 flex items-center gap-3 rounded-card border border-bad-seed bg-bad-bg px-3 py-2.5 shadow-card">
            <span className="grid size-[30px] flex-none place-items-center rounded-full bg-surface text-bad">
                <Icon name="pause" className="size-[15px]" />
            </span>
            <div className="min-w-0 flex-1">
                <b className="font-display text-sm text-bad-seed-ink">Your trial ended.</b>{' '}
                <span className="text-[13px]">Sending is paused until you choose a plan.</span>
                <small className="block text-xs text-ink-muted">
                    {canManage
                        ? 'Nothing is lost: your addresses, templates, contacts and campaigns are kept.'
                        : 'Ask the workspace owner to choose a plan.'}
                </small>
            </div>
            {canManage && (
                <Button onClick={() => setChoosing(true)}>
                    Choose a plan<span className="font-medium opacity-75 max-sm:hidden"> · from $5/month</span>
                </Button>
            )}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

function needsOf(workspace: ReturnType<typeof useWorkspace>, props: Props): Need[] {
    const { connection, regions, problems, identities, ai_drafts, first_run, has_templates, has_keys, billing } = props;
    const { paused, can_resume } = props;
    const { base } = workspace;
    const managesConnection = workspace.role === 'owner' || workspace.role === 'admin';
    const log =
        connection && managesConnection
            ? { label: 'View progress', href: `${base}/aws-connections/${connection.id}` }
            : undefined;
    const needs: Need[] = [];
    const late = billing?.subscription?.past_due_since;

    if (paused !== null) {
        needs.push({
            tone: 'bad',
            title: 'Sending is paused',
            detail: paused || 'Sesame paused this workspace. Nothing is sent until it’s resumed.',
            action: can_resume
                ? { label: 'Resume sending', href: `${base}/sending-pause`, method: 'delete' }
                : undefined,
        });
    }

    if (billing && (!billing.can_send || late)) {
        needs.push({
            tone: 'bad',
            title: 'Billing needs attention',
            detail: billing.can_send
                ? 'A payment failed. Sending stops a week later unless it goes through.'
                : billing.trial?.ended
                  ? 'The trial ended. Sending is paused until the owner chooses a plan.'
                  : 'Sending is stopped until this workspace has an active subscription.',
            action: { label: 'Open billing', href: `${base}/settings` },
        });
    }

    if (!connection) {
        needs.push({
            tone: 'warn',
            title: 'Connect your AWS account',
            detail: 'Sesame sends through SES in your own AWS account.',
            action: { label: 'Start', href: `${base}/aws-connections/create` },
        });
    } else if (connection?.status === 'failed') {
        needs.push({
            tone: 'bad',
            title: 'Sesame couldn’t verify your AWS access',
            detail: connection.last_error ?? 'Check the role or keys and try again.',
            action: { label: 'Try again', href: `${base}/aws-connections/create` },
        });
    } else if (problems.length > 0) {
        needs.push({
            tone: 'bad',
            title: 'Some regions couldn’t be set up',
            detail: problems.join(' · '),
            action: log,
        });
    } else if (regions.length === 0 || regions.some((region) => region.status === 'pending')) {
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
                title: `${identity.name} is waiting for its DNS records`,
                detail: 'Sesame checks on its own, and AWS keeps trying for up to 72 hours.',
                action: {
                    label: 'Check DNS now',
                    href: `${base}/identities/${identity.id}/dns-checks`,
                    method: 'post',
                    primary: true,
                },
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
        if (region.status !== 'ready') {
            continue;
        }
        if (region.access === 'sandbox') {
            needs.push({
                tone: 'warn',
                title: `${region.region} is still in the sandbox`,
                detail: `${number(region.max_24h)} emails a day, to verified recipients only. AWS reviews requests, usually within a day.`,
                action: {
                    label: 'Request production access',
                    href: `${base}/settings/aws?production=${region.region}`,
                },
            });
        } else if (region.access === 'review') {
            needs.push({
                tone: 'info',
                title: `${region.region} production access is under review`,
                detail: 'AWS usually answers within a day.',
                action: { label: 'View', href: `${base}/settings/aws` },
            });
        }
    }

    if (!workspace.locked.includes('mailboxes')) {
        for (const inbox of props.inboxes.filter((inbox) => !inbox.receiving)) {
            needs.push({
                tone: 'warn',
                icon: 'inbox',
                title: `${inbox.name} hasn’t received any email yet`,
                detail: 'Check it’s forwarded or its DNS record is in place, then send a test.',
                action: { label: 'Finish setup', href: `${base}/inboxes/${inbox.id}` },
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

    if (first_run && regions.some((region) => region.status === 'ready')) {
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

/** The small links in a card's header: where to go next from what the card shows. */
function CardLinks({ links }: { links: { label: string; href: string }[] }) {
    return (
        <span className="flex items-center gap-3">
            {links.map((link) => (
                <Link
                    key={link.href}
                    href={link.href}
                    className="text-[13px] font-semibold whitespace-nowrap no-underline"
                >
                    {link.label}
                </Link>
            ))}
        </span>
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
                <>
                    <CardLinks links={[{ label: 'View campaign', href: path }]} />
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
                </>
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
                <ProgressBar percent={progress} striped={!paused} />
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

function UnansweredCard({ conversations }: { conversations: Unanswered[] }) {
    const { base } = useWorkspace();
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
                        <span className="grid size-9 flex-none place-items-center rounded-full bg-fill text-xs font-bold">
                            {initials(name)}
                        </span>
                        <span className="min-w-0 flex-1">
                            <span className="flex flex-wrap items-center gap-x-1.5">
                                <b className="text-[13.5px]">{name}</b>
                                <span className="text-xs text-ink-muted">in {conversation.inbox}</span>
                                <span className="rounded-full bg-warn-bg px-2 text-[11.5px] font-semibold text-warn">
                                    no reply {ago(conversation.last_message_at).replace(' ago', '')}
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
                    className="grid grid-cols-[48px_110px_minmax(0,1fr)] items-center gap-2 border-b border-line px-3.5 py-2.5 text-[13px] last:border-b-0"
                >
                    <span className="text-ink-muted tabular-nums">{clock(event.occurred_at)}</span>
                    <EventDot type={event.event_type} />
                    <span className="truncate">{event.recipient}</span>
                </div>
            ))}
            {events.length === 0 && (
                <p className="m-0 px-3.5 py-4 text-[13px] text-ink-muted">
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
                        className="flex items-center gap-2 rounded-control border border-line bg-surface px-2.5 py-2 text-[13px] font-semibold text-ink no-underline shadow-card hover:bg-fill hover:no-underline"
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

function RegionsCard({ regions, firstRun }: { regions: Region[]; firstRun: boolean }) {
    const { base } = useWorkspace();

    return (
        <Card
            title="Regions"
            actions={
                firstRun ? (
                    <span className="text-[12.5px] text-ink-muted">Found in your AWS account</span>
                ) : (
                    <CardLinks
                        links={[
                            { label: 'Add region', href: `${base}/settings/aws?enable=1` },
                            { label: 'Manage', href: `${base}/settings/aws` },
                        ]}
                    />
                )
            }
            flush
        >
            {regions.map((region) => (
                <div
                    key={region.region}
                    className="flex flex-col gap-2 border-b border-line px-3.5 py-3 last:border-b-0"
                >
                    <div className="flex items-center gap-2">
                        <code className="font-mono text-[13px]">{region.region}</code>
                        {region.status === 'ready' ? (
                            <RegionStatus status={region.access} />
                        ) : (
                            <Pill status={statusPills[region.status].pill}>{statusPills[region.status].label}</Pill>
                        )}
                        <span className="ml-auto font-mono text-[12.5px] text-ink-muted tabular-nums">
                            {number(region.sent_24h)} / {number(region.max_24h)}
                        </span>
                    </div>
                    <Meter used={region.sent_24h} max={region.max_24h} warn={region.access === 'sandbox'} />
                    <small className="text-xs text-ink-muted">
                        Sent today ·{' '}
                        {region.access === 'sandbox'
                            ? `${number(region.max_rate)} a second · verified recipients only`
                            : `up to ${number(region.max_rate)} emails a second`}
                    </small>
                </div>
            ))}
            {regions.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No regions yet.</p>}
        </Card>
    );
}

function greeting() {
    const hour = new Date().getHours();

    if (hour < 12) {
        return 'Good morning';
    }

    return hour < 18 ? 'Good afternoon' : 'Good evening';
}
