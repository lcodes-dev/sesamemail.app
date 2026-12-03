import type { ComponentProps } from 'react';

interface Props extends ComponentProps<'input'> {
    label: string;
    error?: string;
    hint?: React.ReactNode;
    mono?: boolean;
}

export default function Field({ label, error, hint, mono = false, className = '', ...input }: Props) {
    return (
        <label className="flex flex-col gap-1.5">
            <span className="text-[12.5px] font-semibold text-ink-muted">{label}</span>
            <input
                className={`h-10 rounded-lg border bg-surface px-2.5 text-base outline-none focus:border-primary sm:text-sm ${error ? 'border-bad' : 'border-line'} ${mono ? 'font-mono text-[13px]' : ''} ${className}`}
                aria-invalid={error ? true : undefined}
                {...input}
            />
            {error ? (
                <span className="text-xs text-bad">{error}</span>
            ) : (
                hint && <span className="text-xs text-ink-muted">{hint}</span>
            )}
        </label>
    );
}
