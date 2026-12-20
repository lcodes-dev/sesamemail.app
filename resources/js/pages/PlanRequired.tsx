import { router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import PlanPicker from '@/components/billing/PlanPicker';
import { ProductChip, usePortal } from '@/components/billing/parts';
import Button from '@/components/ui/Button';
import Icon, { type IconName } from '@/components/ui/Icon';
import PageHeader from '@/components/ui/PageHeader';
import { Avatar } from '@/components/ui/primitives';
import AppLayout from '@/layouts/AppLayout';
import {
    addOnOf,
    addOnPrice,
    addOns,
    includes,
    isEnding,
    isLate,
    per,
    planNames,
    planWith,
    price,
    upgradeDelta,
} from '@/lib/billing';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, Feature } from '@/types';

interface Props {
    feature: Feature;
    billing: Billing | null;
    can_manage_billing: boolean;
}

const pitches: Record<Feature, { title: string; lead: string; points: [IconName, string, string][] }> = {
    mailboxes: {
        title: 'One shared inbox for support@ and hello@',
        lead: 'Customer email lands in one place and your team answers it together. No forwarding, no shared passwords.',
        points: [
            ['person', 'Assign conversations', 'Everyone sees who’s on it, so nobody answers twice.'],
            ['chat', 'Private notes', 'Talk it over beside the thread. Customers never see them.'],
            ['reply', 'Replies from your own domain', 'Answers go out from your address, sent through your AWS.'],
        ],
    },
    marketing: {
        title: 'Newsletters and campaigns, from your own AWS',
        lead: 'Build your audience, write a campaign and send it to thousands, at the same SES rates you already pay.',
        points: [
            ['audience', 'Audience lists and imports', 'Bring contacts in from a CSV and keep them in lists.'],
            ['campaigns', 'Campaigns', 'Write, schedule and send, then see opens and clicks.'],
            [
                'shield',
                'Unsubscribes handled for you',
                'Unsubscribe and preference pages, kept in sync with your lists.',
            ],
        ],
    },
};

export default function PlanRequired({ feature, billing, can_manage_billing }: Props) {
    const { base, name: workspaceName } = useWorkspace();
    const { url } = usePage();
    const portal = usePortal();
    const [choosing, setChoosing] = useState(false);
    const [processing, setProcessing] = useState(false);
    const key = addOnOf[feature];
    const addOn = addOns[key];
    const other = key === 'inbox' ? addOns.marketing : addOns.inbox;
    const subscription = billing?.subscribed ? billing.subscription : null;
    const late = isLate(subscription?.status);
    const ending = isEnding(subscription?.status);
    const frozen = late || ending;
    const next =
        subscription &&
        planWith(
            key === 'inbox' || includes(subscription.plan).inbox,
            key === 'marketing' || includes(subscription.plan).marketing,
        );
    const interval = subscription?.interval ?? 'monthly';
    const delta = subscription && next ? upgradeDelta(subscription.plan, next, interval) : addOnPrice(key, interval);
    const title =
        feature === 'mailboxes'
            ? 'Inbox'
            : url.includes('/contact-lists') || url.includes('/suppressions')
              ? 'Audience'
              : 'Campaigns';
    const pitch = pitches[feature];

    const add = () => {
        if (frozen) {
            return;
        }
        if (!subscription || !next) {
            setChoosing(true);
            return;
        }
        router.put(
            `${base}/subscription`,
            { plan: next, interval: subscription.interval },
            {
                onStart: () => setProcessing(true),
                onFinish: () => setProcessing(false),
                onSuccess: () => router.reload(),
            },
        );
    };

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description={`Not in your plan · ${workspaceName} ${subscription ? `is on ${planNames[subscription.plan]}${subscription.plan === 'send' ? ' only' : ''}` : 'has no plan'}`}
            />

            <section className="grid overflow-hidden rounded-card border border-line bg-surface shadow-card lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                <div className="flex flex-col gap-5 p-6 sm:p-9">
                    <div>
                        <span className="flex items-center gap-2 text-xs font-semibold text-ink-muted">
                            <ProductChip product={key} />
                            {addOn.name} add-on
                        </span>
                        <h2 className="mt-3.5 mb-0 max-w-[420px] font-display text-[28px] leading-8 font-extrabold tracking-[-0.03em]">
                            {pitch.title}
                        </h2>
                        <p className="mt-2.5 mb-0 max-w-[430px] text-sm text-ink-muted">{pitch.lead}</p>
                    </div>
                    <ul className="m-0 grid list-none gap-3.5 p-0">
                        {pitch.points.map(([icon, heading, text]) => (
                            <li key={heading} className="flex items-start gap-3">
                                <span className="grid size-[30px] flex-none place-items-center rounded-lg bg-fill">
                                    <Icon name={icon} className="size-4" />
                                </span>
                                <span>
                                    <b className="block text-sm font-semibold">{heading}</b>
                                    <span className="block text-ui text-ink-muted">{text}</span>
                                </span>
                            </li>
                        ))}
                    </ul>

                    <div className="mt-auto border-t border-line pt-5">
                        {can_manage_billing ? (
                            <>
                                <p className="m-0 text-ui text-ink-muted">
                                    <strong className="mr-1.5 font-display text-2xl font-extrabold tracking-[-0.02em] text-ink">
                                        +${delta}
                                        {per(interval)}
                                    </strong>
                                    {subscription
                                        ? `added to ${planNames[subscription.plan]}`
                                        : 'on top of Send, from $5/month'}
                                </p>
                                <div className="mt-3.5 flex flex-wrap items-center gap-4">
                                    {late ? (
                                        <Button onClick={portal.open} disabled={portal.opening}>
                                            Update card in Creem
                                            <Icon name="external" className="size-3.5" />
                                        </Button>
                                    ) : ending ? (
                                        <Button onClick={portal.open} disabled={portal.opening}>
                                            Manage in Creem
                                            <Icon name="external" className="size-3.5" />
                                        </Button>
                                    ) : (
                                        <Button onClick={add} disabled={processing}>
                                            Add {addOn.name}
                                        </Button>
                                    )}
                                    {!frozen && (
                                        <button
                                            type="button"
                                            onClick={() => setChoosing(true)}
                                            className="cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold text-accent"
                                        >
                                            Compare plans
                                        </button>
                                    )}
                                </div>
                                <p className="mt-3 mb-0 max-w-[420px] text-xs text-ink-muted">
                                    {late ? (
                                        'A payment failed. Update the card in Creem first; plan changes wait until the payment goes through.'
                                    ) : ending ? (
                                        'Your plan is scheduled to end. Undo the cancellation in Creem before adding an add-on.'
                                    ) : subscription && next ? (
                                        <>
                                            Your plan becomes{' '}
                                            <b className="font-semibold text-ink">
                                                {planNames[next]} at ${price(next, interval)}
                                                {per(interval)}
                                            </b>
                                            , charged now for the rest of this period.
                                        </>
                                    ) : (
                                        `You choose the base plan and add-ons at checkout. ${addOn.name} is ticked for you.`
                                    )}
                                </p>
                                {next && next !== 'engage' && !frozen && (
                                    <p className="mt-1.5 mb-0 text-xs text-ink-muted">
                                        Want {other.name} too? <b className="font-semibold text-ink">Engage</b> has
                                        Inbox and Marketing for ${price('engage', interval)}
                                        {per(interval)}.
                                    </p>
                                )}
                            </>
                        ) : (
                            <>
                                <b className="text-ui font-semibold">Only the workspace owner can add {addOn.name}.</b>
                                {billing?.owner && (
                                    <div className="mt-3 flex items-center gap-3 rounded-control border border-line bg-subtle px-3 py-2.5">
                                        <Avatar name={billing.owner} />
                                        <span>
                                            <b className="block text-ui font-semibold">{billing.owner}</b>
                                            <small className="text-xs text-ink-muted">Owner</small>
                                        </span>
                                    </div>
                                )}
                            </>
                        )}
                    </div>
                </div>

                <Preview feature={feature} />
            </section>

            {choosing && billing && (
                <PlanPicker
                    billing={billing}
                    preselect={key}
                    lead={`${title} need${title === 'Campaigns' ? '' : 's'} the ${addOn.name} add-on. We’ve added it for you.`}
                    onClose={() => setChoosing(false)}
                />
            )}
        </AppLayout>
    );
}

const sampleConversations = [
    { name: 'Priya Raman', subject: 'Invoice for November shows the wrong VAT number', status: 'Open', time: '15:07' },
    { name: 'Hugo Martin', subject: 'Can we move our team to annual billing?', status: 'Open', time: '14:42' },
    { name: 'Diego Alvarez', subject: 'Password reset emails aren’t arriving', status: 'Open', time: '11:18' },
    { name: 'Grace Kim', subject: 'Thanks, that fixed it!', status: 'Closed', time: '09:54' },
];

const sampleCampaigns = [
    { name: 'December product update', detail: '12,480 contacts', when: 'Dec 18' },
    { name: 'Early access is open', detail: '4,210 contacts', when: 'Nov 27' },
    { name: 'October changelog', detail: '11,902 contacts', when: 'Oct 31' },
    { name: 'Welcome, beta testers', detail: '812 contacts', when: 'Oct 12' },
];

/** An illustration of the add-on in use, so the owner sees what they'd get. */
function Preview({ feature }: { feature: Feature }) {
    return (
        <div aria-hidden="true" className="relative hidden overflow-hidden border-l border-line bg-fill p-8 lg:block">
            <div className="pointer-events-none overflow-hidden rounded-card border border-line bg-surface shadow-card select-none">
                {feature === 'mailboxes' ? (
                    <>
                        <div className="flex gap-2 border-b border-line px-3 py-2.5 text-ui">
                            <span className="rounded-full bg-fill px-2.5 py-1 font-semibold">support@ · 4</span>
                            <span className="px-2.5 py-1 text-ink-muted">hello@ · 2</span>
                        </div>
                        {sampleConversations.map((row) => (
                            <div key={row.name} className="flex gap-3 border-b border-line px-3.5 py-3 last:border-0">
                                <Avatar name={row.name} />
                                <div className="min-w-0 flex-1">
                                    <div className="flex text-ui">
                                        <b className="font-semibold">{row.name}</b>
                                        <span className="ml-auto text-xs text-ink-muted">{row.time}</span>
                                    </div>
                                    <p className="m-0 truncate text-ui text-ink-muted">{row.subject}</p>
                                    <span
                                        className={`mt-1 inline-block rounded-full px-2 py-px text-xs font-semibold ${row.status === 'Open' ? 'bg-warn-bg text-warn' : 'bg-ok-bg text-ok'}`}
                                    >
                                        {row.status}
                                    </span>
                                </div>
                            </div>
                        ))}
                    </>
                ) : (
                    <>
                        <div className="grid grid-cols-3 border-b border-line">
                            {[
                                ['Contacts', '12,480'],
                                ['Opened', '48.2%'],
                                ['Clicked', '11.6%'],
                            ].map(([label, value]) => (
                                <div key={label} className="px-3.5 py-3">
                                    <small className="text-xs text-ink-muted">{label}</small>
                                    <strong className="block font-display text-xl font-extrabold">{value}</strong>
                                </div>
                            ))}
                        </div>
                        {sampleCampaigns.map((row) => (
                            <div
                                key={row.name}
                                className="flex items-center gap-3 border-b border-line px-3.5 py-3 last:border-0"
                            >
                                <div className="min-w-0 flex-1">
                                    <b className="block text-ui font-semibold">{row.name}</b>
                                    <small className="text-xs text-ink-muted">Sent · {row.detail}</small>
                                </div>
                                <span className="text-xs text-ink-muted">{row.when}</span>
                            </div>
                        ))}
                    </>
                )}
            </div>
        </div>
    );
}
