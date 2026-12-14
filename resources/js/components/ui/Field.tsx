import type { ComponentProps } from 'react';

interface FieldBase {
    label: React.ReactNode;
    error?: string;
    hint?: React.ReactNode;
}

const controlBase =
    'rounded-lg border bg-surface text-base outline-none focus:border-primary disabled:bg-fill sm:text-sm';

function FieldFooter({ error, hint }: { error?: string; hint?: React.ReactNode }) {
    if (error) {
        return <span className="text-xs text-bad">{error}</span>;
    }

    return hint ? <span className="text-xs text-ink-muted">{hint}</span> : null;
}

export default function Field({
    label,
    error,
    hint,
    mono = false,
    className = '',
    ...input
}: ComponentProps<'input'> & FieldBase & { mono?: boolean }) {
    return (
        <label className="flex flex-col gap-1.5">
            <span className="text-ui font-semibold text-ink-muted">{label}</span>
            <input
                className={`h-10 px-2.5 ${controlBase} ${error ? 'border-bad' : 'border-line'} ${mono ? 'font-mono text-ui' : ''} ${className}`}
                aria-invalid={error ? true : undefined}
                {...input}
            />
            <FieldFooter error={error} hint={hint} />
        </label>
    );
}

export function TextareaField({
    label,
    error,
    hint,
    mono = false,
    className = '',
    ...textarea
}: ComponentProps<'textarea'> & FieldBase & { mono?: boolean }) {
    return (
        <label className="flex flex-col gap-1.5">
            <span className="text-ui font-semibold text-ink-muted">{label}</span>
            <textarea
                className={`px-3 py-2 ${controlBase} ${error ? 'border-bad' : 'border-line'} ${mono ? 'font-mono text-ui' : ''} ${className}`}
                aria-invalid={error ? true : undefined}
                {...textarea}
            />
            <FieldFooter error={error} hint={hint} />
        </label>
    );
}

export function SelectField({
    label,
    error,
    hint,
    className = '',
    children,
    ...select
}: ComponentProps<'select'> & FieldBase) {
    return (
        <label className="flex flex-col gap-1.5">
            <span className="text-ui font-semibold text-ink-muted">{label}</span>
            <select
                className={`h-10 cursor-pointer px-2.5 ${controlBase} ${error ? 'border-bad' : 'border-line'} ${className}`}
                aria-invalid={error ? true : undefined}
                {...select}
            >
                {children}
            </select>
            <FieldFooter error={error} hint={hint} />
        </label>
    );
}

export function CheckboxField({
    label,
    description,
    error,
    className = '',
    ...input
}: Omit<ComponentProps<'input'>, 'type'> & {
    label: React.ReactNode;
    description?: React.ReactNode;
    error?: string;
}) {
    return (
        <label className={`flex cursor-pointer items-start gap-2.5 text-ui ${className}`}>
            <input type="checkbox" className="mt-1" aria-invalid={error ? true : undefined} {...input} />
            <span>
                <span className={description ? 'block font-semibold' : 'block text-ui'}>{label}</span>
                {description && <span className="block text-ui text-ink-muted">{description}</span>}
                {error && <span className="block text-xs text-bad">{error}</span>}
            </span>
        </label>
    );
}
