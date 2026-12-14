import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import PageHeader from '@/components/ui/PageHeader';
import PlanPicker from '@/components/billing/PlanPicker';
import AppLayout from '@/layouts/AppLayout';
import { addOns, includes, per, planNames, planWith, price } from '@/lib/billing';
import { useWorkspace } from '@/lib/hooks';
import type { Billing, Feature } from '@/types';

interface Props {
    feature: Feature;
    billing: Billing | null;
    can_manage_billing: boolean;
}

const addOnOf = { marketing: 'marketing', mailboxes: 'inbox' } as const;

const unlocks = {
    marketing: 'Lists, contacts, imports and campaigns, with unsubscribe and preference pages handled for you.',
    mailboxes: 'A shared inbox for support@ and hello@, answered by your team.',
};

export default function PlanRequired({ feature, billing, can_manage_billing }: Props) {
    const { base } = useWorkspace();
    const [choosing, setChoosing] = useState(false);
    const [processing, setProcessing] = useState(false);
    const addOn = addOns[addOnOf[feature]];
    const subscription = billing?.subscribed ? billing.subscription : null;
    const next =
        subscription &&
        planWith(
            feature === 'mailboxes' || includes(subscription.plan).inbox,
            feature === 'marketing' || includes(subscription.plan).marketing,
        );

    const add = () => {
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
        <AppLayout title={addOn.name}>
            <PageHeader title={addOn.name} description="Not in this workspace’s plan" />

            <section className="mx-auto mt-10 grid max-w-[460px] justify-items-center gap-3 rounded-card border border-line bg-surface px-6 py-8 text-center shadow-card">
                <span className="grid size-11 place-items-center rounded-full bg-fill text-ink-muted">
                    <Icon name="lock" className="size-5" />
                </span>
                <h2 className="m-0 font-display text-xl font-extrabold">
                    Add {addOn.name} for ${addOn.price}/month
                </h2>
                <p className="m-0 text-ui text-ink-muted">{unlocks[feature]}</p>
                {can_manage_billing ? (
                    <>
                        <Button onClick={add} disabled={processing}>
                            Add {addOn.name}
                        </Button>
                        {subscription && next && (
                            <small className="text-xs text-ink-muted">
                                Your plan becomes {planNames[next]} at ${price(next, subscription.interval)}
                                {per(subscription.interval)}, charged now for the rest of this period.
                            </small>
                        )}
                    </>
                ) : (
                    <p className="m-0 text-ui">Ask the workspace owner to add {addOn.name}.</p>
                )}
            </section>

            {choosing && billing && <PlanPicker billing={billing} onClose={() => setChoosing(false)} />}
        </AppLayout>
    );
}
