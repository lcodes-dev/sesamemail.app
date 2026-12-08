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

const sendIncludes = [
    'Addresses and domains',
    'Regions',
    'Sending API',
    'Templates with AI editing',
    'Events',
    'Webhooks',
    'MCP',
];

export default function PlanPicker({ billing, onClose }: { billing: Billing; onClose: () => void }) {
    const { base } = useWorkspace();
    const [interval, setInterval] = useState<BillingInterval>('monthly');
    const [chosen, setChosen] = useState({ inbox: true, marketing: true });
    const [processing, setProcessing] = useState(false);
    const plan = planWith(chosen.inbox, chosen.marketing);
    const separately =
        price('send', interval) + (addOns.inbox.price + addOns.marketing.price) * (interval === 'yearly' ? 10 : 1);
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
            lead={
                trial
                    ? `Your trial ends ${day(trial.ends_at)}; you won’t be charged before then.`
                    : 'Billed by Creem. AWS bills your sending directly.'
            }
            onClose={onClose}
            wide
            footer={
                <>
                    <span className="flex flex-wrap items-baseline gap-x-2 text-sm">
                        {plan === 'engage' && (
                            <span className="rounded-full bg-ink px-2 py-0.5 text-xs font-bold text-honey">Engage</span>
                        )}
                        <span>
                            <strong className="font-display text-lg font-extrabold">${price(plan, interval)}</strong>
                            {per(interval)}
                        </span>
                        {plan === 'engage' && (
                            <>
                                <s className="text-[12.5px] text-ink-muted">${separately}</s>
                                <span className="text-[13px] font-semibold text-ok">
                                    you save ${separately - price(plan, interval)}
                                </span>
                            </>
                        )}
                    </span>
                    <Button onClick={checkout} disabled={processing}>
                        Continue to checkout
                    </Button>
                </>
            }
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
                    className="flex cursor-pointer items-center gap-3 rounded-xl border border-line bg-surface px-3.5 py-2.5 text-left text-ink aria-pressed:bg-page"
                >
                    <span
                        className={`grid size-[18px] flex-none place-items-center rounded-[5px] border-[1.5px] ${chosen[key] ? 'border-ink bg-ink text-page' : 'border-ink-muted'}`}
                    >
                        {chosen[key] && <Icon name="check" className="size-3" />}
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
        </Dialog>
    );
}
