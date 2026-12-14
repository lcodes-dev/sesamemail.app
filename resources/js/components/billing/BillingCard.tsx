import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Dialog from '@/components/ui/Dialog';
import Pill from '@/components/ui/Pill';
import PlanPicker from '@/components/billing/PlanPicker';
import ProgressBar from '@/components/ui/ProgressBar';
import { TRIAL_DAYS, addOns, includes, per, planNames, planWith, price, subscriptionPills } from '@/lib/billing';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, BillingInterval, Plan } from '@/types';

export default function BillingCard({ billing }: { billing: Billing }) {
    const [choosing, setChoosing] = useState(false);
    const { subscription, trial } = billing;
    const pill = subscription && !billing.subscribed && subscriptionPills[subscription.status];

    return (
        <Card
            title="Billing"
            actions={
                pill ? (
                    <Pill tone={pill.tone}>{pill.label}</Pill>
                ) : (
                    <span className="text-xs text-ink-muted">Owners only</span>
                )
            }
            flush
            footer={
                <span className="mr-auto text-ui text-ink-muted">AWS bills sending directly to your AWS account.</span>
            }
        >
            {billing.subscribed && subscription ? (
                <Subscribed subscription={subscription} />
            ) : (
                <div className="grid gap-2 p-3.5">
                    <div className="flex flex-wrap items-baseline gap-2 font-display text-lg leading-tight font-bold">
                        {trial && !trial.ended ? 'Free trial' : 'No plan'}
                        {trial && !trial.ended && (
                            <span className="font-sans text-ui font-medium text-ink-muted">
                                {trial.days_left === 0 ? 'ends today' : `${trial.days_left} days left`} · ends{' '}
                                {day(trial.ends_at)}
                            </span>
                        )}
                    </div>
                    {trial && !trial.ended && (
                        <ProgressBar percent={((TRIAL_DAYS - trial.days_left) / TRIAL_DAYS) * 100} />
                    )}
                    <p className="m-0 text-ui text-ink-muted">
                        {trial && !trial.ended
                            ? 'Everything is unlocked. Choose a plan from $5/month to keep sending after the trial.'
                            : 'Sending is paused until you choose a plan. Nothing is lost.'}
                    </p>
                    <Button className="justify-self-start" onClick={() => setChoosing(true)}>
                        Choose a plan
                    </Button>
                </div>
            )}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </Card>
    );
}

type Change = { plan: Plan; interval: BillingInterval; title: string; lead: string; action: string };

function Subscribed({ subscription }: { subscription: NonNullable<Billing['subscription']> }) {
    const { base } = useWorkspace();
    const [change, setChange] = useState<Change | null>(null);
    const [processing, setProcessing] = useState(false);
    const { plan, interval } = subscription;
    const has = includes(plan);
    const ending = subscription.status === 'scheduled_cancel' || subscription.status === 'canceled';
    const other: BillingInterval = interval === 'monthly' ? 'yearly' : 'monthly';
    const send = (path: string, data = {}) =>
        router.post(`${base}/${path}`, data, {
            onStart: () => setProcessing(true),
            onFinish: () => setProcessing(false),
        });
    const apply = () =>
        router.put(
            `${base}/subscription`,
            { plan: change!.plan, interval: change!.interval },
            {
                onStart: () => setProcessing(true),
                onFinish: () => setProcessing(false),
                onSuccess: () => setChange(null),
            },
        );

    const toggle = (key: keyof typeof addOns): Change => {
        const next = planWith(
            key === 'inbox' ? !has.inbox : has.inbox,
            key === 'marketing' ? !has.marketing : has.marketing,
        );
        const adding = !has[key];

        return {
            plan: next,
            interval,
            title: `${adding ? 'Add' : 'Remove'} ${addOns[key].name}?`,
            lead: adding
                ? `Your plan becomes ${planNames[next]} at $${price(next, interval)}${per(interval)}. You’re charged the difference for the rest of this period now.`
                : `Your plan becomes ${planNames[next]} at $${price(next, interval)}${per(interval)} from the next charge.`,
            action: adding ? `Add ${addOns[key].name}` : `Remove ${addOns[key].name}`,
        };
    };

    return (
        <>
            <div className="flex flex-wrap items-baseline gap-2 p-3.5 font-display text-lg leading-tight font-bold">
                {planNames[plan]}
                <span className="font-sans text-ui font-medium text-ink-muted">
                    ${price(plan, interval)}
                    {per(interval)}
                    {subscription.current_period_end &&
                        ` · ${ending ? 'ends' : 'next charge'} ${day(subscription.current_period_end)}`}
                </span>
            </div>
            {subscription.past_due_since && (
                <p className="m-0 px-3.5 pb-3 text-xs text-bad">
                    A payment failed. Sending stops a week after it unless the card is updated.
                </p>
            )}
            {(['inbox', 'marketing'] as const).map((key) => (
                <div key={key} className="flex items-center gap-2.5 border-t border-line px-3.5 py-2">
                    <div className="grid gap-px">
                        <b className="flex items-center gap-2 text-ui font-semibold">
                            {addOns[key].name}
                            <Pill tone={has[key] ? 'ok' : 'neutral'}>{has[key] ? 'On' : 'Off'}</Pill>
                        </b>
                        <small className="text-xs text-ink-muted">
                            {has[key] ? `+$${addOns[key].price}/month` : addOns[key].description}
                        </small>
                    </div>
                    {has[key] ? (
                        <button
                            type="button"
                            className="ml-auto cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold text-ink-muted"
                            onClick={() => setChange(toggle(key))}
                        >
                            Remove {addOns[key].name}
                        </button>
                    ) : (
                        <Button variant="secondary" className="ml-auto" onClick={() => setChange(toggle(key))}>
                            Add {addOns[key].name} (+${addOns[key].price})
                        </Button>
                    )}
                </div>
            ))}
            <div className="flex flex-wrap items-center gap-2 border-t border-line px-3.5 py-2.5 text-ui">
                <button
                    type="button"
                    className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-info"
                    onClick={() =>
                        setChange({
                            plan,
                            interval: other,
                            title: `Switch to ${other} billing?`,
                            lead:
                                other === 'yearly'
                                    ? `You pay $${price(plan, 'yearly')} a year from now, less what’s left of this month.`
                                    : `You pay $${price(plan, 'monthly')} a month from the next charge.`,
                            action: `Switch to ${other}`,
                        })
                    }
                >
                    Switch to {other}
                </button>
                <span className="text-ink-muted">
                    ${price(plan, other)}
                    {per(other)}
                    {other === 'yearly' && ', 2 months free'}
                </span>
                {subscription.creem_customer_id && (
                    <button
                        type="button"
                        className="ml-auto cursor-pointer border-0 bg-transparent p-0 font-semibold text-info"
                        onClick={() => send('billing-portals')}
                        disabled={processing}
                    >
                        Manage billing ↗
                    </button>
                )}
            </div>
            {change && (
                <Dialog
                    title={change.title}
                    lead={change.lead}
                    onClose={() => setChange(null)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setChange(null)}>
                                Cancel
                            </Button>
                            <Button onClick={apply} disabled={processing}>
                                {change.action}
                            </Button>
                        </>
                    }
                />
            )}
        </>
    );
}
