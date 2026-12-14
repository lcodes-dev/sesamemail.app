import { router } from '@inertiajs/react';
import { useState } from 'react';

import Icon, { type IconName } from '@/components/ui/Icon';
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
