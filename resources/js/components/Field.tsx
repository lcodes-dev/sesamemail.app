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
            <span className="text-[12.5px] font-medium">{label}</span>
            <input
                className={`h-[38px] rounded-lg border bg-surface px-3 text-sm outline-none focus:border-ink ${error ? 'border-bad' : 'border-field'} ${mono ? 'font-mono text-[13px]' : ''} ${className}`}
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
