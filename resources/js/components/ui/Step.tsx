import Icon from '@/components/ui/Icon';

export default function Step({
    number,
    title,
    tone = 'fill',
    children,
}: {
    number: number;
    title?: string;
    tone?: 'fill' | 'solid';
    children: React.ReactNode;
}) {
    const badge = tone === 'solid' ? 'bg-ink text-page' : 'bg-fill text-ink-soft';

    return (
        <li className="flex items-start gap-2.5">
            <span className={`grid size-6 shrink-0 place-items-center rounded-full text-xs font-bold ${badge}`}>
                {number}
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-1">
                {title && <b className="font-semibold">{title}</b>}
                <div className={title ? 'text-ink-muted' : ''}>{children}</div>
            </div>
        </li>
    );
}

const setupBadges = {
    done: 'bg-ok-bg text-ok',
    current: 'bg-primary text-primary-ink',
    later: 'border border-line text-ink-muted',
};

export function SetupStep({
    number,
    state,
    title,
    summary,
    keepOpen = false,
    children,
}: {
    number: number;
    state: 'done' | 'current' | 'later';
    title: string;
    summary?: React.ReactNode;
    keepOpen?: boolean;
    children: React.ReactNode;
}) {
    const open = state === 'current' || (state === 'done' && keepOpen);

    return (
        <div className="flex gap-3 px-4 py-3.5">
            <span
                className={`grid size-6 flex-none place-items-center rounded-full text-xs font-bold ${setupBadges[state]}`}
            >
                {state === 'done' ? <Icon name="check" className="size-3.5" /> : number}
            </span>
            <div className="min-w-0 flex-1">
                <div className="flex min-h-6 items-center gap-3">
                    <b className={`font-semibold ${state === 'later' ? 'text-ink-muted' : ''}`}>{title}</b>
                    {state === 'done' && summary && !keepOpen && (
                        <span className="ml-auto text-right text-ui text-ink-muted">{summary}</span>
                    )}
                </div>
                {open && children}
            </div>
        </div>
    );
}
