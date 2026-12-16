import { useId } from 'react';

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

export function SesameSeed({ className = 'size-6' }: { className?: string }) {
    const gradientId = useId();

    return (
        <svg viewBox="0 0 32 32" fill="none" aria-hidden="true" className={className}>
            <defs>
                <linearGradient id={gradientId} x1="8" y1="4" x2="24" y2="28" gradientUnits="userSpaceOnUse">
                    <stop offset="0%" stopColor="#f2bf48" />
                    <stop offset="55%" stopColor="#dc9a12" />
                    <stop offset="100%" stopColor="#b67908" />
                </linearGradient>
            </defs>
            <g transform="rotate(-24 16 16)">
                <path
                    d="M16 3.5C20.2 3.5 24.8 11.8 24.8 18.8C24.8 24.6 21 28.5 16 28.5C11 28.5 7.2 24.6 7.2 18.8C7.2 11.8 11.8 3.5 16 3.5Z"
                    fill={`url(#${gradientId})`}
                    stroke="#9f6704"
                    strokeOpacity="0.25"
                    strokeWidth="0.75"
                />
                <path
                    d="M18 9C19.6 9 21.1 12.1 21.1 14.7C21.1 16.8 19.7 18.1 18 18.1C16.3 18.1 14.9 16.8 14.9 14.7C14.9 12.1 16.4 9 18 9Z"
                    fill="#fffcf8"
                    fillOpacity="0.78"
                />
            </g>
        </svg>
    );
}

export function Logo() {
    return (
        <div className="flex items-center gap-2 font-display text-xl font-extrabold tracking-[-0.04em]">
            <SesameSeed className="size-6 shrink-0" />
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
