import { router } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import Icon, { type IconName } from '@/components/ui/Icon';
import { TRIAL_DAYS } from '@/lib/billing';
import { useWorkspace } from '@/lib/hooks';

type Product = 'send' | 'inbox' | 'marketing';

const chips: Record<Product, { icon: IconName; section: string }> = {
    send: { icon: 'send', section: 'senders' },
    inbox: { icon: 'inbox', section: 'inbox' },
    marketing: { icon: 'campaigns', section: 'campaigns' },
};

export function ProductChip({ product, muted = false }: { product: Product; muted?: boolean }) {
    const chip = chips[product];

    return (
        <span
            className={`grid size-7 flex-none place-items-center rounded-full bg-(--section) text-bubble-ink ${muted ? 'opacity-55' : ''}`}
            style={{ '--section': `var(--section-${chip.section})` } as React.CSSProperties}
        >
            <Icon name={chip.icon} className="size-[15px]" />
        </span>
    );
}

export function EngageBadge({ muted = false }: { muted?: boolean }) {
    return (
        <span
            className={`rounded-full px-2 py-0.5 text-xs font-bold ${muted ? 'bg-fill text-ink-muted' : 'bg-panel text-honey'}`}
        >
            Engage
        </span>
    );
}

export function TrialProgress({ daysLeft, showCounts = false }: { daysLeft: number; showCounts?: boolean }) {
    const used = TRIAL_DAYS - daysLeft;

    return (
        <div className={showCounts ? 'px-3.5 pt-3' : 'px-3.5 pb-3.5'}>
            <div className="flex gap-1" aria-hidden="true">
                {Array.from({ length: TRIAL_DAYS }, (_, index) => (
                    <span
                        key={index}
                        className={`h-1.5 flex-1 rounded-full ${index < used ? 'bg-primary' : 'bg-fill'}`}
                    />
                ))}
            </div>
            {showCounts && (
                <div className="mt-1.5 flex justify-between text-xs text-ink-muted">
                    <span>
                        {used} of {TRIAL_DAYS} days used
                    </span>
                    <span>{daysLeft} to go</span>
                </div>
            )}
        </div>
    );
}

/** A checkout the owner started and left without paying, until they dismiss it or a plan arrives. */
export function UnfinishedCheckout({ onChoose }: { onChoose: () => void }) {
    const { base } = useWorkspace();
    const dismiss = () => router.delete(`${base}/unfinished-checkout`, { preserveScroll: true });

    return (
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
            <Button variant="secondary" size="sm" className="ml-1.5" onClick={onChoose}>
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
    );
}

/** Opens Creem's customer portal, where the owner changes the card, reads invoices or cancels. */
export function usePortal() {
    const { base } = useWorkspace();
    const [opening, setOpening] = useState(false);

    const open = () =>
        router.post(
            `${base}/billing-portals`,
            {},
            { onStart: () => setOpening(true), onFinish: () => setOpening(false) },
        );

    return { open, opening };
}
