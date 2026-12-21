const tones = {
    primary: 'bg-primary',
    ok: 'bg-ok',
    warn: 'bg-warn',
    ink: 'bg-ink/75',
};

export default function ProgressBar({
    percent,
    striped = false,
    size = 'md',
    tone = 'primary',
    className = '',
}: {
    percent: number;
    striped?: boolean;
    size?: 'md' | 'sm';
    tone?: keyof typeof tones;
    className?: string;
}) {
    const clamped = Math.max(0, Math.min(100, percent));

    return (
        <div
            role="progressbar"
            aria-valuenow={Math.round(clamped)}
            aria-valuemin={0}
            aria-valuemax={100}
            className={`overflow-hidden rounded-full bg-fill ${size === 'sm' ? 'h-[5px]' : 'h-2'} ${className}`}
        >
            <div
                className={`h-full rounded-full ${tones[tone]} ${striped ? 'bg-[repeating-linear-gradient(45deg,transparent_0_6px,rgba(255,255,255,.35)_6px_12px)]' : ''}`}
                style={{ width: `${Math.max(clamped, 1)}%` }}
            />
        </div>
    );
}
