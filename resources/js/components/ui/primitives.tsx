export function initials(name: string) {
    return name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((word) => word[0]?.toUpperCase())
        .join('');
}

export function Avatar({
    name,
    size = 'size-9 text-xs',
    tone = 'bg-fill',
    empty = false,
}: {
    name: string;
    size?: string;
    tone?: string;
    empty?: boolean;
}) {
    if (empty) {
        return <span className={`shrink-0 rounded-full border border-dashed border-field ${size}`} />;
    }

    return (
        <span
            className={`grid shrink-0 place-items-center rounded-full font-bold ${tone === 'bg-fill' ? 'text-ink' : 'text-bubble-ink'} ${size} ${tone}`}
        >
            {initials(name)}
        </span>
    );
}

const badgeTones = {
    urgent: 'bg-panel text-honey',
    neutral: 'bg-fill text-ink-muted',
    solid: 'bg-ink text-page',
    surface: 'bg-surface text-ink-muted',
};

export function CountBadge({
    count,
    tone = 'neutral',
    className = '',
}: {
    count: number;
    tone?: keyof typeof badgeTones;
    className?: string;
}) {
    if (count <= 0) {
        return null;
    }

    return (
        <span
            className={`inline-grid h-[18px] min-w-[18px] place-items-center rounded-full px-[7px] text-[11px] leading-[18px] font-semibold tabular-nums ${badgeTones[tone]} ${className}`}
        >
            {count}
        </span>
    );
}

export function Counted({
    count,
    tone = 'urgent',
    children,
}: {
    count: number;
    tone?: keyof typeof badgeTones;
    children: string;
}) {
    return (
        <>
            {children}
            <CountBadge count={count} tone={tone} />
        </>
    );
}

export function Kbd({ children }: { children: React.ReactNode }) {
    return (
        <kbd className="inline-grid h-[18px] min-w-[18px] place-items-center rounded border border-line bg-surface px-1 font-mono text-[10.5px] leading-none font-medium text-ink-muted">
            {children}
        </kbd>
    );
}

export function Logo() {
    return (
        <div className="flex items-center gap-2 font-display text-xl font-extrabold tracking-[-0.04em]">
            <span className="seed relative mr-0.5 h-[21px] w-[15px] -rotate-[24deg] bg-primary">
                <span className="seed absolute top-[3px] right-[3px] h-[7px] w-[5px] bg-white/70" />
            </span>
            sesame
        </div>
    );
}

export function RowAction({
    label,
    onClick,
    className = '',
}: {
    label: string;
    onClick: () => void;
    className?: string;
}) {
    return (
        <button
            type="button"
            className={`cursor-pointer border-0 bg-transparent text-ui font-semibold text-ink-muted hover:text-bad ${className}`}
            onClick={onClick}
        >
            {label}
        </button>
    );
}

export function Waiting({
    title,
    children,
    className = '',
}: {
    title: string;
    children?: React.ReactNode;
    className?: string;
}) {
    return (
        <div className={`flex gap-2.5 rounded-xl border border-dashed border-field bg-subtle px-3.5 py-3 ${className}`}>
            <span className="mt-0.5 size-4 flex-none animate-spin rounded-full border-2 border-field border-t-primary" />
            <div className="min-w-0 flex-1">
                <b className="block font-semibold">{title}</b>
                {children && <div className="text-ui text-ink-muted">{children}</div>}
            </div>
        </div>
    );
}
