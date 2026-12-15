import { Link, router } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import PlanPicker from '@/components/billing/PlanPicker';
import { usePortal } from '@/components/billing/parts';
import Button, { ButtonLink } from '@/components/ui/Button';
import Icon, { type IconName } from '@/components/ui/Icon';
import { useToast } from '@/components/ui/Toast';
import { TRIAL_DAYS, per, planNames, price, weekday } from '@/lib/billing';
import { day } from '@/lib/format';
import { usePollWhile, useQuery, useWorkspace } from '@/lib/hooks';
import type { Billing, SubscriptionStatus } from '@/types';

interface Props {
    billing: Billing;
    canManage: boolean;
}

/** The one billing card Overview shows, if any: the trial, a checkout just finished, or a payment problem. */
export function BillingStatus({ billing, canManage }: Props) {
    const checkout = useQuery().get('checkout') === 'done';

    return (
        <>
            <StatusCard billing={billing} canManage={canManage} checkout={checkout} />
            {canManage && !checkout && billing.unfinished_checkout && <UnfinishedCheckout billing={billing} />}
        </>
    );
}

function StatusCard({ billing, canManage, checkout }: Props & { checkout: boolean }) {
    const { subscription, trial } = billing;

    if (checkout && canManage) {
        return <CheckoutDone billing={billing} />;
    }
    if ((subscription?.status === 'past_due' || subscription?.status === 'unpaid') && billing.subscribed) {
        return <PaymentFailed billing={billing} canManage={canManage} />;
    }
    if (subscription && !billing.subscribed) {
        return <SendingPaused billing={billing} canManage={canManage} />;
    }
    if (trial?.ended) {
        return <TrialEnded billing={billing} canManage={canManage} />;
    }
    if (trial) {
        return <TrialBox billing={billing} canManage={canManage} />;
    }

    return null;
}

function IconChip({ name, tone = 'warn' }: { name: IconName; tone?: 'warn' | 'bad' | 'ok' }) {
    const tones = { warn: 'bg-warn-bg text-warn', bad: 'bg-surface text-bad', ok: 'bg-ok-bg text-ok' };

    return (
        <span className={`grid size-8 flex-none place-items-center rounded-lg ${tones[tone]}`}>
            <Icon name={name} className="size-4" />
        </span>
    );
}

function PlansFooter({ onChoose }: { onChoose: () => void }) {
    return (
        <footer className="flex flex-wrap items-center gap-3 px-3.5 pb-3.5">
            <span className="text-ui text-ink-muted">
                Plans from <b className="font-semibold text-ink">$5/month</b> · AWS bills your sending directly
            </span>
            <Button className="ml-auto" onClick={onChoose}>
                Choose a plan
            </Button>
        </footer>
    );
}

export function TrialBox({ billing, canManage }: Props) {
    const [choosing, setChoosing] = useState(false);
    const trial = billing.trial!;
    const used = TRIAL_DAYS - trial.days_left;
    const ends = day(trial.ends_at);

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <header className="flex items-center gap-3 px-3.5 pt-3.5">
                <IconChip name="star" />
                <div className="min-w-0 flex-1">
                    <h2 className="m-0 flex flex-wrap items-center gap-2 text-[14.5px]">
                        Free trial
                        <span className="rounded-full bg-warn-bg px-2 py-px text-xs font-semibold text-warn">
                            {trial.days_left === 0
                                ? 'ends today'
                                : `${trial.days_left} day${trial.days_left === 1 ? '' : 's'} left`}
                        </span>
                    </h2>
                    <small className="text-xs text-ink-muted">
                        {canManage ? 'Everything unlocked · no card needed' : 'Everything unlocked for the whole team'}
                    </small>
                </div>
                <div className="text-right">
                    <b className="block text-ui font-semibold">Ends {ends}</b>
                    <small className="text-xs text-ink-muted">{weekday(trial.ends_at)}</small>
                </div>
            </header>

            {canManage ? (
                <>
                    <div className="px-3.5 pt-3">
                        <div className="flex gap-1" aria-hidden="true">
                            {Array.from({ length: TRIAL_DAYS }, (_, index) => (
                                <span
                                    key={index}
                                    className={`h-1.5 flex-1 rounded-full ${index < used ? 'bg-primary' : 'bg-fill'}`}
                                />
                            ))}
                        </div>
                        <div className="mt-1.5 flex justify-between text-xs text-ink-muted">
                            <span>
                                {used} of {TRIAL_DAYS} days used
                            </span>
                            <span>{trial.days_left} to go</span>
                        </div>
                    </div>
                    <p className="mx-3.5 my-3 flex gap-2.5 rounded-control bg-fill px-3 py-2.5 text-ui text-ink-soft">
                        <Icon name="pause" className="mt-0.5 size-4 flex-none text-ink-muted" />
                        <span>
                            Without a plan, <b className="font-semibold text-ink">sending and campaigns pause</b> on{' '}
                            {ends}. Nothing is deleted, and you can pick up where you left off.
                        </span>
                    </p>
                    <PlansFooter onChoose={() => setChoosing(true)} />
                </>
            ) : (
                <p className="mt-3 mb-0 flex gap-2.5 border-t border-line bg-subtle px-3.5 py-2.5 text-ui text-ink-soft">
                    <Icon name="info" className="mt-0.5 size-4 flex-none text-ink-muted" />
                    <span>
                        Only the workspace owner
                        {billing.owner && (
                            <>
                                , <b className="font-semibold text-ink">{billing.owner}</b>,
                            </>
                        )}{' '}
                        can choose a plan. Sending pauses on {ends} if no plan is chosen.
                    </span>
                </p>
            )}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

export function TrialEnded({ billing, canManage }: Props) {
    const [choosing, setChoosing] = useState(false);
    const ended = day(billing.trial!.ends_at);

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <header className="flex items-start gap-3 px-3.5 pt-3.5">
                <IconChip name="pause" />
                <div className="min-w-0">
                    <h2 className="m-0 text-[14.5px]">Trial ended · sending paused</h2>
                    <p className="m-0 text-ui text-ink-muted">
                        Your free trial ended on {ended}.{' '}
                        {canManage
                            ? 'Choose a plan and sending picks up right away.'
                            : `Only the workspace owner${billing.owner ? `, ${billing.owner},` : ''} can choose a plan.`}
                    </p>
                </div>
            </header>
            <div className="grid gap-2 p-3.5 sm:grid-cols-2">
                <Column title="Paused" icon="pause" items={['Sending through the API', 'Campaigns', 'Inbox replies']} />
                <Column
                    title="Kept, nothing deleted"
                    icon="check"
                    items={[
                        'Addresses and templates',
                        'Contacts and campaigns',
                        'Conversations, and new email waiting for you',
                    ]}
                />
            </div>
            {canManage && <PlansFooter onChoose={() => setChoosing(true)} />}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

function Column({ title, icon, items }: { title: string; icon: IconName; items: string[] }) {
    return (
        <div className="rounded-control bg-fill px-3 py-2.5">
            <small className="text-xs font-semibold text-ink-muted">{title}</small>
            <ul className="m-0 mt-1.5 grid list-none gap-1 p-0 text-ui">
                {items.map((item) => (
                    <li key={item} className="flex items-center gap-2">
                        <Icon name={icon} className="size-3.5 flex-none text-ink-muted" />
                        {item}
                    </li>
                ))}
            </ul>
        </div>
    );
}

function PaymentFailed({ billing, canManage }: Props) {
    const { base } = useWorkspace();
    const portal = usePortal();
    const subscription = billing.subscription!;
    const failed = subscription.past_due_since ? ` on ${day(subscription.past_due_since)}` : '';

    return (
        <section className="overflow-hidden rounded-card border border-warn-seed bg-surface shadow-[0_2px_0_var(--color-warn-seed)]">
            <header className="flex items-center gap-3 bg-warn-bg px-3.5 py-3">
                <span className="grid size-8 flex-none place-items-center rounded-lg bg-surface text-warn">
                    <Icon name="card" className="size-4" />
                </span>
                <div className="min-w-0 flex-1">
                    <h2 className="m-0 text-[14.5px]">Payment failed · update your card</h2>
                    <small className="text-xs text-ink-muted">
                        {planNames[subscription.plan]} · ${price(subscription.plan, subscription.interval)}
                        {per(subscription.interval)}
                    </small>
                </div>
            </header>
            <div className="px-3.5 pt-3 text-ui">
                <b className="font-semibold">Your last payment didn’t go through{failed}.</b>
                <p className="mt-1 mb-0 text-ink-soft">
                    Everything keeps working for now. Update the card in Creem before Creem gives up retrying and
                    cancels the plan.
                </p>
            </div>
            <footer className="flex flex-wrap items-center gap-2 p-3.5">
                <span className="flex items-center gap-1.5 text-xs text-ink-muted">
                    <Icon name="refresh" className="size-3.5" />
                    Creem retries the card automatically
                </span>
                {canManage ? (
                    <>
                        <ButtonLink href={`${base}/settings`} variant="secondary" className="ml-auto">
                            Billing settings
                        </ButtonLink>
                        <Button onClick={portal.open} disabled={portal.opening}>
                            Update card in Creem
                            <Icon name="external" className="size-3.5" />
                        </Button>
                    </>
                ) : (
                    <span className="ml-auto text-ui text-ink-muted">
                        Ask {billing.owner || 'the workspace owner'} to update the card.
                    </span>
                )}
            </footer>
        </section>
    );
}

const pausedLeads: Partial<Record<SubscriptionStatus, string>> = {
    paused: 'Your subscription is paused in Creem.',
    disputed: 'A payment on this plan is disputed in Creem.',
};

function SendingPaused({ billing, canManage }: Props) {
    const [choosing, setChoosing] = useState(false);
    const portal = usePortal();
    const subscription = billing.subscription!;
    const ended = subscription.status === 'canceled' || subscription.status === 'expired';
    const rows: [string, string][] = [
        ['Sending and campaigns', 'Paused'],
        ['API sends', 'Rejected'],
        ['Inbox', 'Read-only, new email kept'],
    ];
    const lead = ended
        ? `${planNames[subscription.plan]} ended${subscription.current_period_end ? ` on ${day(subscription.current_period_end)}` : ''}.`
        : (pausedLeads[subscription.status] ?? '');

    return (
        <section className="overflow-hidden rounded-card border border-bad-seed bg-surface shadow-[0_2px_0_var(--color-bad-seed)]">
            <header className="flex items-center gap-3 bg-bad-bg px-3.5 py-3">
                <IconChip name="pause" tone="bad" />
                <div className="min-w-0 flex-1">
                    <h2 className="m-0 text-[14.5px] text-bad-seed-ink">
                        {ended ? 'Sending paused · no plan' : 'Sending paused'}
                    </h2>
                    <small className="text-xs text-ink-muted">{lead}</small>
                </div>
            </header>
            <ul className="m-0 list-none p-0 text-ui">
                {rows.map(([what, state]) => (
                    <li key={what} className="flex items-center gap-2.5 border-t border-line px-3.5 py-2">
                        <span className="size-1.5 flex-none rounded-full bg-bad" />
                        {what}
                        <span className="ml-auto text-ink-muted">{state}</span>
                    </li>
                ))}
            </ul>
            <footer className="flex flex-wrap items-center gap-3 border-t border-line bg-subtle px-3.5 py-3">
                <span className="text-ui text-ink-muted">
                    {ended
                        ? 'Nothing is deleted. Choose a plan and sending picks up right away.'
                        : 'Nothing is deleted. Sending resumes as soon as Creem sorts out the payment.'}
                </span>
                {canManage ? (
                    ended ? (
                        <Button className="ml-auto" onClick={() => setChoosing(true)}>
                            Choose a plan
                        </Button>
                    ) : (
                        <Button className="ml-auto" onClick={portal.open} disabled={portal.opening}>
                            Manage in Creem
                            <Icon name="external" className="size-3.5" />
                        </Button>
                    )
                ) : (
                    <span className="ml-auto text-ui">Ask {billing.owner || 'the workspace owner'}.</span>
                )}
            </footer>
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </section>
    );
}

/** A checkout the owner started and left without paying, until they dismiss it or a plan arrives. */
export function UnfinishedCheckout({ billing }: { billing: Billing }) {
    const { base } = useWorkspace();
    const [choosing, setChoosing] = useState(false);
    const dismiss = () => router.delete(`${base}/unfinished-checkout`, { preserveScroll: true });

    return (
        <>
            <div
                role="status"
                className="fixed bottom-6 left-1/2 z-50 flex max-w-[calc(100vw-40px)] -translate-x-1/2 items-center gap-2.5 rounded-control border border-line bg-surface py-2 pr-2 pl-3 shadow-float"
            >
                <span className="grid size-6 flex-none place-items-center rounded-full bg-fill text-ink-muted">
                    <Icon name="check" className="size-3.5" />
                </span>
                <span className="text-ui text-ink-muted">
                    <b className="font-semibold text-ink">Checkout not finished.</b> You weren’t charged.
                </span>
                <Button variant="secondary" size="sm" className="ml-1.5" onClick={() => setChoosing(true)}>
                    Choose a plan
                </Button>
                <button
                    type="button"
                    aria-label="Dismiss"
                    onClick={dismiss}
                    className="grid size-7 cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill"
                >
                    <Icon name="close" className="size-4" />
                </button>
            </div>
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </>
    );
}

/** Back from Creem's checkout: Creem's webhook may land a moment after the owner does. */
function CheckoutDone({ billing }: { billing: Billing }) {
    const { base } = useWorkspace();
    const toast = useToast();
    const subscription = billing.subscribed ? billing.subscription : null;
    const [waited, setWaited] = useState(false);
    usePollWhile(!subscription && !waited, 2000, ['billing']);

    useEffect(() => {
        const timer = setTimeout(() => setWaited(true), 30000);
        return () => clearTimeout(timer);
    }, []);

    useEffect(() => {
        if (subscription) {
            toast(`You’re on ${planNames[subscription.plan]}.`);
        }
    }, [subscription?.plan]); // eslint-disable-line react-hooks/exhaustive-deps

    const dismiss = () => router.get(base, {}, { replace: true, preserveScroll: true });

    return (
        <section className="flex items-center gap-3 rounded-card border border-line bg-surface px-3.5 py-3 shadow-card">
            {subscription ? (
                <IconChip name="check" tone="ok" />
            ) : (
                <span className="grid size-8 flex-none place-items-center">
                    <span className="size-4 animate-spin rounded-full border-2 border-ink-muted border-r-transparent" />
                </span>
            )}
            <div className="min-w-0 flex-1">
                <b className="block text-ui font-semibold">
                    {subscription
                        ? `You’re on ${planNames[subscription.plan]} · $${price(subscription.plan, subscription.interval)}${per(subscription.interval)}`
                        : waited
                          ? 'Creem is still confirming your payment'
                          : 'Confirming your payment with Creem…'}
                </b>
                <small className="text-xs text-ink-muted">
                    {subscription
                        ? subscription.status === 'trialing'
                            ? 'Your first charge comes when the trial ends. Creem emails the receipt.'
                            : 'Creem emails the receipt.'
                        : 'Your plan shows up here as soon as Creem confirms it. You can keep working meanwhile.'}
                </small>
            </div>
            <Link href={`${base}/settings`} className="text-ui font-semibold text-accent">
                Billing settings
            </Link>
            <button
                type="button"
                aria-label="Dismiss"
                onClick={dismiss}
                className="grid size-7 cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill"
            >
                <Icon name="close" className="size-4" />
            </button>
        </section>
    );
}
