import { Link } from '@inertiajs/react';

import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

export interface AudienceCounts {
    lists: number;
    suppressed: number;
}

export default function AudienceTabs({ current, counts }: { current: keyof AudienceCounts; counts: AudienceCounts }) {
    const { base } = useWorkspace();
    const tabs = [
        { key: 'lists', label: 'Lists', href: `${base}/contact-lists` },
        { key: 'suppressed', label: 'Suppressed', href: `${base}/suppressions` },
    ] as const;

    return (
        <nav className="mb-3 flex gap-1 border-b border-line">
            {tabs.map((tab) => (
                <Link
                    key={tab.key}
                    href={tab.href}
                    aria-current={tab.key === current ? 'page' : undefined}
                    className="-mb-px flex items-center gap-1.5 border-b-2 border-transparent px-2.5 py-2 text-[13.5px] font-semibold text-ink-muted no-underline aria-[current=page]:border-ink aria-[current=page]:text-ink"
                >
                    {tab.label}
                    <span className="rounded-full bg-fill px-1.5 text-xs tabular-nums">{number(counts[tab.key])}</span>
                </Link>
            ))}
        </nav>
    );
}
