import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Dialog from '@/components/Dialog';
import Icon from '@/components/Icon';
import Tabs from '@/components/Tabs';
import { addOns, per, planWith, price } from '@/lib/billing';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, BillingInterval } from '@/types';

const sendIncludes = ['Addresses and domains', 'Regions', 'Sending API', 'Templates with AI editing', 'Events', 'MCP'];

export default function PlanPicker({ billing, onClose }: { billing: Billing; onClose: () => void }) {
    const { base } = useWorkspace();
    const [interval, setInterval] = useState<BillingInterval>('monthly');
    const [chosen, setChosen] = useState({ inbox: false, marketing: false });
    const [processing, setProcessing] = useState(false);
    const plan = planWith(chosen.inbox, chosen.marketing);
    const separately =
        price('send', interval) + (addOns.inbox.price + addOns.marketing.price) * (interval === 'yearly' ? 10 : 1);
    const engage = price('engage', interval);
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
            lead={trial && `Your trial ends ${day(trial.ends_at)}; you won’t be charged before then.`}
            onClose={onClose}
            wide
        >
            <div className="flex items-center gap-2.5">
                <Tabs options={{ monthly: 'Monthly', yearly: 'Yearly' }} value={interval} onChange={setInterval} />
                <small className="text-[12.5px] font-semibold text-ok">Yearly: 2 months free</small>
            </div>

            <div className="rounded-xl border border-line bg-page px-3.5 py-3">
                <div className="flex items-baseline gap-2">
                    <h3 className="m-0 font-display text-base font-bold">Send</h3>
                    <span className="text-[12.5px] text-ink-muted max-sm:hidden">Everything to send from your app</span>
                    <span className="ml-auto text-[13px] whitespace-nowrap text-ink-muted">
                        <strong className="font-display text-xl font-extrabold text-ink">
                            ${price('send', interval)}
                        </strong>
                        {per(interval)}
                    </span>
                </div>
                <ul className="mt-2.5 mb-0 grid list-none gap-x-4 gap-y-1.5 border-t border-line p-0 pt-2.5 text-[13px] sm:grid-cols-2">
                    {sendIncludes.map((feature) => (
                        <li key={feature} className="flex items-center gap-2">
                            <Icon name="check" className="size-[15px] flex-none text-ok" />
                            {feature}
                        </li>
                    ))}
                </ul>
            </div>

            {(['inbox', 'marketing'] as const).map((key) => (
                <button
                    key={key}
                    type="button"
                    aria-pressed={chosen[key]}
                    onClick={() => setChosen({ ...chosen, [key]: !chosen[key] })}
                    className="group flex cursor-pointer items-center gap-3 rounded-xl border border-line bg-surface px-3.5 py-2.5 text-left text-ink hover:border-field aria-pressed:border-field aria-pressed:bg-page"
                >
                    <span className="grid size-[18px] flex-none place-items-center rounded-[5px] border-[1.5px] border-ink-muted/50 text-transparent group-aria-pressed:border-ink group-aria-pressed:bg-ink group-aria-pressed:text-page dark:group-aria-pressed:border-primary dark:group-aria-pressed:bg-primary dark:group-aria-pressed:text-primary-ink">
                        <Icon name="check" className="size-3" />
                    </span>
                    <span>
                        <b className="font-semibold">+ {addOns[key].name}</b>
                        <span className="block text-[12.5px] text-ink-muted">{addOns[key].description}</span>
                    </span>
                    <span className="ml-auto text-[13px] font-semibold whitespace-nowrap">
                        ${addOns[key].price * (interval === 'yearly' ? 10 : 1)}
                        <span className="font-normal text-ink-muted">{per(interval)}</span>
                    </span>
                </button>
            ))}

            <button
                type="button"
                aria-pressed={plan === 'engage'}
                onClick={() =>
                    setChosen(plan === 'engage' ? { inbox: false, marketing: false } : { inbox: true, marketing: true })
                }
                className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed border-primary bg-tint-1 px-3.5 py-2.5 text-left text-ink hover:border-solid aria-pressed:border-solid"
            >
                <span className="rounded-full bg-panel px-2.5 py-0.5 text-xs font-bold text-honey">Engage</span>
                <span className="text-[13px]">
                    <b className="font-semibold">Inbox and Marketing together</b>
                    <span className="block text-[12.5px] text-ink-muted">
                        ${engage}
                        {per(interval)} for everything, instead of ${separately}
                    </span>
                </span>
                <span className="ml-auto text-[13px] font-semibold whitespace-nowrap text-ok">
                    {plan === 'engage' ? (
                        <span className="flex items-center gap-1.5">
                            <Icon name="check" className="size-[15px]" />
                            Saving ${separately - engage}
                        </span>
                    ) : (
                        `Save $${separately - engage}`
                    )}
                </span>
            </button>

            <div className="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-2 border-t border-line pt-3">
                <span className="text-sm">
                    <strong className="font-display text-lg font-extrabold tracking-[-0.03em]">
                        ${price(plan, interval)}
                    </strong>
                    {per(interval)}
                    {plan === 'engage' && (
                        <>
                            <s className="ml-1.5 text-[12.5px] text-ink-muted">${separately}</s>
                            <span className="text-ink-muted"> · </span>
                            <span className="text-[13px] font-semibold text-ok">
                                you save ${separately - price(plan, interval)}
                            </span>
                        </>
                    )}
                </span>
                <Button onClick={checkout} disabled={processing} className="ml-auto">
                    Continue to checkout
                </Button>
            </div>
            <p className="mt-1 mb-0 text-xs text-ink-muted">Billed by Creem · AWS bills your sending directly</p>
        </Dialog>
    );
}
