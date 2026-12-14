import { router } from '@inertiajs/react';
import { useState } from 'react';

import PlanPicker from '@/components/billing/PlanPicker';
import { EngageBadge, ProductChip, usePortal } from '@/components/billing/parts';
import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Icon, { type IconName } from '@/components/ui/Icon';
import Pill from '@/components/ui/Pill';
import {
    TRIAL_DAYS,
    type AddOn,
    addOns,
    graceEnds,
    includes,
    per,
    planNames,
    planWith,
    price,
    subscriptionPills,
} from '@/lib/billing';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, BillingInterval, Plan } from '@/types';

type Subscription = NonNullable<Billing['subscription']>;

const yearlyCost = (plan: Plan, interval: BillingInterval) => price(plan, interval) * (interval === 'yearly' ? 1 : 12);

export default function BillingCard({ billing }: { billing: Billing }) {
    const { subscription, trial } = billing;

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <header className="flex items-center gap-3 border-b border-line px-3.5 py-2.5">
                <h2 className="m-0 flex-1 text-[14.5px]">Billing</h2>
                <span className="text-xs text-ink-muted">Owners only</span>
            </header>
            {billing.subscribed && subscription ? (
                <Subscribed subscription={subscription} />
            ) : trial && !trial.ended ? (
                <OnTrial billing={billing} />
            ) : (
                <NoPlan billing={billing} />
            )}
            <footer className="border-t border-line bg-subtle px-3.5 py-2.5 text-ui text-ink-muted">
                AWS bills sending directly to your AWS account.
            </footer>
        </section>
    );
}

function Heading({
    title,
    pill,
    children,
    action,
}: {
    title: string;
    pill?: React.ReactNode;
    children?: React.ReactNode;
    action?: React.ReactNode;
}) {
    return (
        <div className="flex flex-wrap items-start gap-3 p-3.5">
            <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                    <h3 className="m-0 font-display text-xl leading-tight font-extrabold">{title}</h3>
                    {pill}
                </div>
                {children && <div className="mt-1 text-ui text-ink-muted">{children}</div>}
            </div>
            {action}
        </div>
    );
}

function Row({
    product,
    name,
    addOn = false,
    description,
    price: amount,
    muted = false,
    children,
}: {
    product: 'send' | AddOn;
    name: string;
    addOn?: boolean;
    description: string;
    price?: string;
    muted?: boolean;
    children?: React.ReactNode;
}) {
    return (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2 border-t border-line px-3.5 py-2.5">
            <ProductChip product={product} muted={muted} />
            <div className="min-w-0 flex-1">
                <b className="text-ui font-semibold">{name}</b>
                {addOn && <span className="text-ui text-ink-muted"> · add-on</span>}
                <small className="block text-xs text-ink-muted">{description}</small>
            </div>
            {amount && <span className="w-28 text-right text-ui">{amount}</span>}
            <div className="flex min-w-36 items-center justify-end gap-2.5">{children}</div>
        </div>
    );
}

const tag = (text: string) => (
    <span className="rounded-full bg-fill px-2 py-0.5 text-xs font-semibold text-ink-muted">{text}</span>
);

const sendDescription = 'Addresses, sending API, templates, events, regions and MCP';

function Facts({ items }: { items: [string, React.ReactNode][] }) {
    return (
        <div className="grid border-t border-line sm:grid-cols-[1.6fr_1fr_1fr]">
            {items.map(([label, value], index) => (
                <div
                    key={label}
                    className={`px-3.5 py-2.5 ${index > 0 ? 'border-line max-sm:border-t sm:border-l' : ''}`}
                >
                    <small className="block text-xs text-ink-muted">{label}</small>
                    <span className="text-ui">{value}</span>
                </div>
            ))}
        </div>
    );
}

function OnTrial({ billing }: { billing: Billing }) {
    const [choosing, setChoosing] = useState(false);
    const trial = billing.trial!;

    return (
        <>
            <Heading
                title="Free trial"
                pill={<Pill tone="warn">{trial.days_left === 0 ? 'Ends today' : `${trial.days_left} days left`}</Pill>}
                action={<ChooseButton onClick={() => setChoosing(true)} />}
            >
                Everything is unlocked until {day(trial.ends_at)}. Without a plan, sending and campaigns pause then;
                nothing is deleted.
            </Heading>
            <div className="flex gap-1 px-3.5 pb-3.5" aria-hidden="true">
                {Array.from({ length: TRIAL_DAYS }, (_, index) => (
                    <span
                        key={index}
                        className={`h-1.5 flex-1 rounded-full ${index < TRIAL_DAYS - trial.days_left ? 'bg-primary' : 'bg-fill'}`}
                    />
                ))}
            </div>
            <Products />
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </>
    );
}

function NoPlan({ billing }: { billing: Billing }) {
    const [choosing, setChoosing] = useState(false);
    const portal = usePortal();
    const { subscription } = billing;
    const late = subscription?.status === 'past_due' || subscription?.status === 'unpaid';
    const pill = subscription && subscriptionPills[subscription.status];

    return (
        <>
            <Heading
                title={late && subscription ? planNames[subscription.plan] : 'No plan'}
                pill={pill && <Pill tone={pill.tone}>{late ? 'Sending paused' : pill.label}</Pill>}
                action={
                    late ? (
                        <Button onClick={portal.open} disabled={portal.opening}>
                            Update card in Creem
                            <Icon name="external" className="size-3.5" />
                        </Button>
                    ) : (
                        <ChooseButton onClick={() => setChoosing(true)} />
                    )
                }
            >
                {late && subscription
                    ? `A payment failed on ${day(subscription.past_due_since ?? '')} and still hasn’t gone through, so sending and campaigns are paused. Nothing is deleted.`
                    : subscription
                      ? `${planNames[subscription.plan]} ended${subscription.current_period_end ? ` ${day(subscription.current_period_end)}` : ''}. Sending and campaigns are paused; addresses, templates, contacts and conversations are kept.`
                      : billing.trial
                        ? `Your trial ended ${day(billing.trial.ends_at)}. Sending and campaigns are paused; addresses, templates, contacts and conversations are kept.`
                        : 'Choose a plan to send from this workspace.'}
            </Heading>
            <Products notInPlan />
            {subscription && (
                <Facts
                    items={[
                        [
                            'Last plan',
                            <>
                                {planNames[subscription.plan]} · {subscription.interval}
                            </>,
                        ],
                        ['Next charge', late ? 'Retrying' : 'None'],
                        [
                            'Invoices',
                            subscription.creem_customer_id ? (
                                <PortalLink portal={portal}>Past invoices in Creem</PortalLink>
                            ) : (
                                'None'
                            ),
                        ],
                    ]}
                />
            )}
            {choosing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </>
    );
}

function ChooseButton({ onClick }: { onClick: () => void }) {
    return (
        <div className="grid justify-items-end gap-1">
            <Button onClick={onClick}>Choose a plan</Button>
            <small className="text-xs text-ink-muted">From $5/month</small>
        </div>
    );
}

function Products({ notInPlan = false }: { notInPlan?: boolean }) {
    return (
        <>
            <div className="flex border-t border-line px-3.5 pt-2.5 pb-1 text-xs font-semibold text-ink-muted">
                <span className="flex-1">Products</span>
                <span className="w-28 text-right">Price</span>
                <span className="min-w-36" />
            </div>
            <Row product="send" name="Send" description={sendDescription} price="$5/month" muted={notInPlan}>
                {tag(notInPlan ? 'Not in plan' : 'Included in trial')}
            </Row>
            {(['inbox', 'marketing'] as const).map((key) => (
                <Row
                    key={key}
                    product={key}
                    name={addOns[key].name}
                    addOn
                    description={addOns[key].description}
                    price={`+$${addOns[key].price}/month`}
                    muted={notInPlan}
                >
                    {tag(notInPlan ? 'Not in plan' : 'Included in trial')}
                </Row>
            ))}
        </>
    );
}

interface Change {
    plan: Plan;
    interval: BillingInterval;
    kind: 'add' | 'remove' | 'interval';
    addOn?: AddOn;
}

function Subscribed({ subscription }: { subscription: Subscription }) {
    const portal = usePortal();
    const [change, setChange] = useState<Change | null>(null);
    const { plan, interval, status } = subscription;
    const has = includes(plan);
    const late = status === 'past_due';
    const ending = status === 'scheduled_cancel' || status === 'canceled';
    const frozen = late || ending;
    const other: BillingInterval = interval === 'monthly' ? 'yearly' : 'monthly';
    const end = subscription.current_period_end && day(subscription.current_period_end);
    const pill = subscriptionPills[status];
    const amount = `$${price(plan, interval)}${per(interval)}`;
    const times = interval === 'yearly' ? 10 : 1;

    const toggle = (key: AddOn): Change => ({
        plan: planWith(key === 'inbox' ? !has.inbox : has.inbox, key === 'marketing' ? !has.marketing : has.marketing),
        interval,
        kind: has[key] ? 'remove' : 'add',
        addOn: key,
    });
    const missing = (['inbox', 'marketing'] as const).find((key) => !has[key]);

    return (
        <>
            <Heading
                title={planNames[plan]}
                pill={<Pill tone={pill.tone}>{ending && end ? `Cancels ${end}` : pill.label}</Pill>}
                action={
                    ending && subscription.creem_customer_id ? (
                        <Button onClick={portal.open} disabled={portal.opening}>
                            Manage in Creem
                            <Icon name="external" className="size-3.5" />
                        </Button>
                    ) : undefined
                }
            >
                {ending ? (
                    `Your plan ends ${end ?? 'at the end of this period'}. After that sending and campaigns pause; nothing is deleted. You can undo the cancellation in Creem.`
                ) : late && subscription.past_due_since ? (
                    <>
                        <b className="font-semibold text-ink">{amount}</b> · past due since{' '}
                        {day(subscription.past_due_since)}
                    </>
                ) : (
                    <>
                        <b className="font-semibold text-ink">{amount}</b>
                        {end && ` · next charge ${end}`}
                    </>
                )}
            </Heading>

            {late && subscription.past_due_since && (
                <div className="mx-3.5 mb-3.5 flex flex-wrap items-center gap-3 rounded-control border border-warn-seed bg-warn-bg px-3.5 py-2.5 text-ui">
                    <Icon name="info" className="size-4 flex-none text-warn" />
                    <span className="min-w-0 flex-1">
                        Your last payment didn’t go through on {day(subscription.past_due_since)}. Sending keeps working
                        until {day(graceEnds(subscription.past_due_since))}, then pauses unless the card is updated.
                    </span>
                    {subscription.creem_customer_id && (
                        <Button onClick={portal.open} disabled={portal.opening}>
                            Update card in Creem
                            <Icon name="external" className="size-3.5" />
                        </Button>
                    )}
                </div>
            )}

            <div className="flex border-t border-line px-3.5 pt-2.5 pb-1 text-xs font-semibold text-ink-muted">
                <span className="flex-1">In your plan</span>
                <span className="w-28 text-right">Price</span>
                <span className="min-w-36 text-right">{late && 'Changes paused until paid'}</span>
            </div>
            <Row
                product="send"
                name="Send"
                description={sendDescription}
                price={`$${price('send', interval)}${per(interval)}`}
            >
                {tag('Included')}
            </Row>
            {(['inbox', 'marketing'] as const).map((key) => (
                <Row
                    key={key}
                    product={key}
                    name={addOns[key].name}
                    addOn
                    description={addOns[key].description}
                    price={has[key] && plan !== 'engage' ? `+$${addOns[key].price * times}${per(interval)}` : undefined}
                    muted={!has[key]}
                >
                    {has[key] ? (
                        <>
                            {!ending && (
                                <button
                                    type="button"
                                    disabled={frozen}
                                    onClick={() => setChange(toggle(key))}
                                    className="cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold text-ink-muted hover:text-ink disabled:cursor-not-allowed disabled:opacity-50"
                                >
                                    Remove
                                </button>
                            )}
                            <Pill tone="ok">{plan === 'engage' ? 'In Engage' : 'On'}</Pill>
                        </>
                    ) : (
                        <>
                            {tag('Off')}
                            {!ending && (
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    disabled={frozen}
                                    onClick={() => setChange(toggle(key))}
                                >
                                    Add {addOns[key].name}
                                    <span className="font-normal text-ink-muted">
                                        +${addOns[key].price * times}
                                        {per(interval)}
                                    </span>
                                </Button>
                            )}
                        </>
                    )}
                </Row>
            ))}
            {missing && !ending && (
                <div
                    className={`mx-3.5 mb-3 flex flex-wrap items-center gap-2.5 rounded-control border border-dashed border-primary/60 px-3 py-2 text-ui ${frozen ? 'opacity-50' : ''}`}
                >
                    <EngageBadge muted={frozen} />
                    <span>
                        {plan === 'send'
                            ? 'Add both and switch to Engage: '
                            : `Add ${addOns[missing].name} and switch to Engage: `}
                        <b className="font-semibold">
                            ${price('engage', interval)}
                            {per(interval)}
                        </b>{' '}
                        instead of ${price('send', interval) + (addOns.inbox.price + addOns.marketing.price) * times}.
                    </span>
                    {plan === 'send' && (
                        <button
                            type="button"
                            disabled={frozen}
                            onClick={() => setChange({ plan: 'engage', interval, kind: 'add' })}
                            className="ml-auto cursor-pointer border-0 bg-transparent p-0 text-ui font-semibold text-accent disabled:cursor-not-allowed"
                        >
                            Switch to Engage
                        </button>
                    )}
                </div>
            )}

            <Facts
                items={[
                    [
                        'Billing cycle',
                        <>
                            {interval === 'monthly' ? 'Monthly' : 'Yearly'}
                            {!ending && (
                                <>
                                    {' · '}
                                    <button
                                        type="button"
                                        disabled={frozen}
                                        onClick={() => setChange({ plan, interval: other, kind: 'interval' })}
                                        className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-accent disabled:cursor-not-allowed disabled:opacity-50"
                                    >
                                        Switch to {other}
                                    </button>{' '}
                                    <span className="text-ink-muted">
                                        (${price(plan, other)}
                                        {per(other)}
                                        {other === 'yearly' && ', 2 months free'})
                                    </span>
                                </>
                            )}
                        </>,
                    ],
                    [
                        'Next charge',
                        ending ? (
                            <>
                                None<span className="text-ink-muted"> · ends {end}</span>
                            </>
                        ) : late ? (
                            <>
                                Retrying<span className="text-ink-muted"> · ${price(plan, interval)} due</span>
                            </>
                        ) : end ? (
                            `${end} · $${price(plan, interval)}`
                        ) : (
                            '—'
                        ),
                    ],
                    [
                        'Payments',
                        subscription.creem_customer_id ? (
                            <PortalLink portal={portal}>Card and invoices in Creem</PortalLink>
                        ) : (
                            'Card and invoices in Creem'
                        ),
                    ],
                ]}
            />

            {change && <ConfirmChange subscription={subscription} change={change} onClose={() => setChange(null)} />}
        </>
    );
}

function PortalLink({ portal, children }: { portal: ReturnType<typeof usePortal>; children: React.ReactNode }) {
    return (
        <button
            type="button"
            onClick={portal.open}
            disabled={portal.opening}
            className="inline-flex cursor-pointer items-center gap-1 border-0 bg-transparent p-0 font-semibold text-accent"
        >
            {children}
            <Icon name="external" className="size-3.5" />
        </button>
    );
}

function ConfirmChange({
    subscription,
    change,
    onClose,
}: {
    subscription: Subscription;
    change: Change;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const [processing, setProcessing] = useState(false);
    const { plan, interval } = subscription;
    const end = subscription.current_period_end ? day(subscription.current_period_end) : null;
    // As the server decides: a plan that costs more over a year is charged now, anything else waits for the next charge.
    const dearer = yearlyCost(change.plan, change.interval) > yearlyCost(plan, interval);
    const when = dearer ? 'From today' : end ? `From ${end}` : 'From the next charge';
    const name = change.addOn ? addOns[change.addOn].name : planNames[change.plan];

    const apply = () =>
        router.put(
            `${base}/subscription`,
            { plan: change.plan, interval: change.interval },
            {
                onStart: () => setProcessing(true),
                onFinish: () => setProcessing(false),
                onSuccess: onClose,
            },
        );

    const title =
        change.kind === 'interval'
            ? `Switch to ${change.interval} billing?`
            : change.kind === 'remove'
              ? `Remove ${name}?`
              : change.addOn
                ? `Add ${name}?`
                : `Switch to ${name}?`;
    const lead = dearer
        ? 'You’re charged the difference for the rest of this period now.'
        : `Your plan changes from the next charge${end ? ` on ${end}` : ''}.`;
    const action =
        change.kind === 'interval'
            ? `Switch to ${change.interval}`
            : change.kind === 'remove'
              ? `Remove ${name}`
              : change.addOn
                ? `Add ${name}`
                : `Switch to ${name}`;

    const notes: [IconName, React.ReactNode][] =
        change.kind === 'remove' && change.addOn === 'inbox'
            ? [
                  ['clock', `Inbox keeps working until ${end ?? 'the end of this period'}.`],
                  [
                      'inbox',
                      'After that, your shared inboxes stop receiving email and stay read-only until you add Inbox back.',
                  ],
                  ['refresh', 'Conversations are kept the whole time.'],
                  ['card', 'No refund for the current period.'],
              ]
            : change.kind === 'remove' && change.addOn === 'marketing'
              ? [
                    ['clock', `Marketing keeps working until ${end ?? 'the end of this period'}.`],
                    ['campaigns', 'After that, lists and campaigns lock until you add Marketing back.'],
                    ['refresh', 'Contacts and campaigns are kept the whole time.'],
                    ['card', 'No refund for the current period.'],
                ]
              : change.kind === 'interval' && change.interval === 'monthly'
                ? [['clock', `You stay on yearly billing until ${end ?? 'the end of this period'}.`]]
                : [];

    return (
        <Dialog
            title={title}
            lead={lead}
            onClose={onClose}
            footer={
                <>
                    <span />
                    <span className="flex gap-2">
                        <Button variant="secondary" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button
                            variant={change.kind === 'remove' ? 'danger' : 'primary'}
                            onClick={apply}
                            disabled={processing}
                        >
                            {action}
                        </Button>
                    </span>
                </>
            }
        >
            <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
                <PlanBox label="Now" plan={plan} interval={interval} muted />
                <Icon name="arrow" className="size-4 text-ink-muted" />
                <PlanBox label={when} plan={change.plan} interval={change.interval} />
            </div>
            {notes.length > 0 && (
                <ul className="m-0 grid list-none gap-2 p-0 text-ui">
                    {notes.map(([icon, text]) => (
                        <li key={icon} className="flex gap-2.5">
                            <Icon name={icon} className="mt-0.5 size-4 flex-none text-ink-muted" />
                            {text}
                        </li>
                    ))}
                </ul>
            )}
        </Dialog>
    );
}

function PlanBox({
    label,
    plan,
    interval,
    muted = false,
}: {
    label: string;
    plan: Plan;
    interval: BillingInterval;
    muted?: boolean;
}) {
    return (
        <div
            className={`rounded-control border px-3 py-2.5 ${muted ? 'border-line bg-fill' : 'border-primary/60 bg-surface shadow-card'}`}
        >
            <small className="block text-xs text-ink-muted">{label}</small>
            <b className={`block text-ui font-semibold ${muted ? 'text-ink-soft' : ''}`}>{planNames[plan]}</b>
            <span className="text-ui text-ink-muted">
                <strong className={`font-display text-lg font-extrabold ${muted ? 'text-ink-soft' : 'text-ink'}`}>
                    ${price(plan, interval)}
                </strong>
                {per(interval)}
            </span>
        </div>
    );
}
