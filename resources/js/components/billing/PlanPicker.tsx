import { router } from '@inertiajs/react';
import { useState } from 'react';

import { EngageBadge, ProductChip } from '@/components/billing/parts';
import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import Icon from '@/components/ui/Icon';
import {
    type AddOn,
    addOnPrice,
    addOns,
    engageSavings,
    per,
    planNames,
    planWith,
    price,
    sendIncludes,
} from '@/lib/billing';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, BillingInterval } from '@/types';

interface Props {
    billing: Billing;
    onClose: () => void;
    /** The add-on the owner came for, ticked to start with. */
    preselect?: AddOn;
    lead?: string;
}

export default function PlanPicker(props: Props) {
    return props.billing.plans_soon ? <PlansSoon onClose={props.onClose} /> : <Picker {...props} />;
}

function PlansSoon({ onClose }: { onClose: () => void }) {
    return (
        <Dialog
            title="Plans are coming soon"
            lead="We’re finishing the last steps to take payments, so plans can’t be chosen just yet."
            onClose={onClose}
            footer={
                <Button className="ml-auto" onClick={onClose}>
                    Got it
                </Button>
            }
        >
            <p className="m-0 flex gap-2.5 rounded-control bg-fill px-3 py-2.5 text-ui text-ink-soft">
                <Icon name="star" className="mt-0.5 size-4 flex-none text-ink-muted" />
                <span>
                    Your <b className="font-semibold text-ink">free trial is extended</b> until plans are available.
                    Everything stays unlocked, and nothing pauses in the meantime.
                </span>
            </p>
        </Dialog>
    );
}

function Picker({ billing, onClose, preselect, lead }: Props) {
    const { base } = useWorkspace();
    const [interval, setInterval] = useState<BillingInterval>('monthly');
    const [chosen, setChosen] = useState({ inbox: preselect === 'inbox', marketing: preselect === 'marketing' });
    const [processing, setProcessing] = useState(false);
    const plan = planWith(chosen.inbox, chosen.marketing);
    const engage = plan === 'engage';
    const saving = engageSavings(interval);
    const separately = price('engage', interval) + saving;
    const trial = billing.trial && !billing.trial.ended ? billing.trial : null;

    const checkout = () =>
        router.post(
            `${base}/checkouts`,
            { plan, interval },
            { onStart: () => setProcessing(true), onFinish: () => setProcessing(false) },
        );

    return (
        <Dialog
            title="Choose a plan"
            lead={lead ?? (trial && `Your trial ends ${day(trial.ends_at)}; you won’t be charged before then.`)}
            onClose={onClose}
            wide
            dismissible={!processing}
            closeButton={!processing}
            footer={
                <div className="w-full">
                    <div className="flex flex-wrap items-end gap-x-3 gap-y-2">
                        <div>
                            <small className="block text-xs text-ink-muted">Total</small>
                            <span className="text-sm text-ink-muted">
                                <strong className="font-display text-2xl font-extrabold tracking-[-0.03em] text-ink">
                                    ${price(plan, interval)}
                                </strong>
                                {per(interval)}
                                {engage && (
                                    <>
                                        <s className="ml-1.5 text-ui">${separately}</s>
                                        <span className="ml-1.5 rounded-full bg-ok-bg px-1.5 py-px text-xs font-bold text-ok">
                                            Save ${saving}
                                        </span>
                                    </>
                                )}
                            </span>
                            <small className="block text-xs text-ink-muted">
                                {planNames[plan]} · billed {interval}
                                {trial ? `, from when your trial ends on ${day(trial.ends_at)}` : ', from today'}
                            </small>
                        </div>
                        <div className="ml-auto grid justify-items-end gap-1">
                            <Button onClick={checkout} disabled={processing}>
                                {processing ? (
                                    <>
                                        <span className="size-3.5 animate-spin rounded-full border-2 border-current border-r-transparent" />
                                        Opening Creem checkout…
                                    </>
                                ) : (
                                    <>
                                        Continue to checkout
                                        <Icon name="arrow" className="size-4" />
                                    </>
                                )}
                            </Button>
                            {processing && (
                                <small className="text-right text-xs text-ink-muted">
                                    The secure payment page opens on creem.io.
                                    <br />
                                    You’ll come back to Sesame after paying.
                                </small>
                            )}
                        </div>
                    </div>
                    <p className="mt-3 mb-0 flex items-center gap-1.5 border-t border-line pt-2.5 text-xs text-ink-muted">
                        <Icon name="lock" className="size-3.5" />
                        Billed by Creem · AWS bills your sending directly
                    </p>
                </div>
            }
        >
            <fieldset disabled={processing} className={`m-0 grid gap-3 border-0 p-0 ${processing ? 'opacity-60' : ''}`}>
                <span className="flex justify-self-start rounded-lg bg-fill p-0.5">
                    {(['monthly', 'yearly'] as const).map((option) => (
                        <button
                            key={option}
                            type="button"
                            aria-pressed={option === interval}
                            onClick={() => setInterval(option)}
                            className={`flex cursor-pointer items-center gap-2 rounded-md border-0 px-2.5 py-1 text-ui font-semibold ${
                                option === interval
                                    ? 'bg-surface text-ink shadow-card'
                                    : 'bg-transparent text-ink-muted'
                            }`}
                        >
                            {option === 'monthly' ? 'Monthly' : 'Yearly'}
                            {option === 'yearly' && (
                                <span className="rounded-full bg-ok-bg px-1.5 py-px text-[11px] font-bold text-ok">
                                    2 months free
                                </span>
                            )}
                        </button>
                    ))}
                </span>

                <Group label="Base plan">
                    <div className="flex items-center gap-3 px-3.5 py-3">
                        <ProductChip product="send" />
                        <span className="min-w-0 flex-1">
                            <b className="block font-semibold">Send</b>
                            <span className="block text-ui text-ink-muted">Everything to send from your app</span>
                        </span>
                        <Amount value={price('send', interval)} interval={interval} />
                    </div>
                    <ul className="m-0 grid list-none gap-x-4 gap-y-1.5 border-t border-line bg-subtle px-3.5 py-2.5 text-ui sm:grid-cols-3">
                        {sendIncludes.map((feature) => (
                            <li key={feature} className="flex items-center gap-2">
                                <Icon name="check" className="size-[14px] flex-none text-ok" />
                                {feature}
                            </li>
                        ))}
                    </ul>
                </Group>

                <Group label="Add-ons">
                    {(['inbox', 'marketing'] as const).map((key, index) => (
                        <button
                            key={key}
                            type="button"
                            aria-pressed={chosen[key]}
                            onClick={() => setChosen({ ...chosen, [key]: !chosen[key] })}
                            className={`group flex w-full cursor-pointer items-center gap-3 border-0 bg-transparent px-3.5 py-2.5 text-left text-ink hover:bg-subtle aria-pressed:bg-subtle ${index > 0 ? 'border-t border-solid border-line' : ''}`}
                        >
                            <Tick on={chosen[key]} />
                            <ProductChip product={key} muted={engage} />
                            <span className={`min-w-0 flex-1 ${engage ? 'opacity-70' : ''}`}>
                                <b className="block font-semibold">{addOns[key].name}</b>
                                <span className="block text-ui text-ink-muted">{addOns[key].description}</span>
                            </span>
                            {engage ? (
                                <span className="text-xs font-semibold text-ink-muted">Included in Engage</span>
                            ) : (
                                <Amount value={addOnPrice(key, interval)} interval={interval} plus />
                            )}
                        </button>
                    ))}
                </Group>

                <div className="flex items-center gap-3 text-xs font-semibold text-ink-muted">
                    <span className="h-px flex-1 bg-line" />
                    or take both
                    <span className="h-px flex-1 bg-line" />
                </div>

                <button
                    type="button"
                    aria-pressed={engage}
                    onClick={() =>
                        setChosen(engage ? { inbox: false, marketing: false } : { inbox: true, marketing: true })
                    }
                    className="flex cursor-pointer items-center gap-3 rounded-xl border border-primary bg-warn-bg px-3.5 py-3 text-left text-ink shadow-[0_2px_0_var(--color-primary)] hover:bg-warn-seed"
                >
                    <Tick on={engage} />
                    <span
                        className="grid size-7 flex-none place-items-center rounded-full bg-(--section) text-bubble-ink"
                        style={{ '--section': 'var(--section-overview)' } as React.CSSProperties}
                    >
                        <Icon name="sparkle" className="size-[15px]" />
                    </span>
                    <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-2">
                            <EngageBadge />
                            <b className="font-semibold">Inbox and Marketing together</b>
                        </span>
                        <span className="mt-0.5 block text-ui text-ink-muted">
                            ${price('engage', interval)}
                            {per(interval)} for everything, instead of ${separately}
                        </span>
                    </span>
                    <span className="rounded-full bg-ok-bg px-2 py-0.5 text-xs font-bold whitespace-nowrap text-ok">
                        Save ${saving}
                    </span>
                </button>
            </fieldset>
        </Dialog>
    );
}

function Group({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="grid gap-1.5">
            <small className="text-xs font-semibold text-ink-muted">{label}</small>
            <div className="overflow-hidden rounded-xl border border-line bg-surface shadow-card">{children}</div>
        </div>
    );
}

function Tick({ on }: { on: boolean }) {
    return (
        <span
            className={`grid size-[18px] flex-none place-items-center rounded-[5px] border-[1.5px] ${
                on
                    ? 'border-ink bg-ink text-page dark:border-primary dark:bg-primary dark:text-primary-ink'
                    : 'border-ink-muted/50 text-transparent'
            }`}
        >
            <Icon name="check" className="size-3" />
        </span>
    );
}

function Amount({ value, interval, plus = false }: { value: number; interval: BillingInterval; plus?: boolean }) {
    return (
        <span className="text-ui whitespace-nowrap text-ink-muted">
            <strong className="font-display text-base font-extrabold text-ink">
                {plus && '+'}${value}
            </strong>
            {per(interval)}
        </span>
    );
}
