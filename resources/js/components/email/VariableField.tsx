import { useRef } from 'react';

import Variables, { type VariableSource } from '@/components/email/Variables';

type Text = HTMLInputElement | HTMLTextAreaElement;

/** Puts text where the cursor is, or at the end of a field nobody has been in. */
export function useInsert(value: string, onChange: (value: string) => void) {
    const field = useRef<Text>(null);
    const touched = useRef(false);

    return {
        field: field as React.RefObject<never>,
        onFocus: () => {
            touched.current = true;
        },
        insert: (text: string) => {
            const at = touched.current ? (field.current?.selectionStart ?? value.length) : value.length;
            const end = touched.current ? (field.current?.selectionEnd ?? at) : at;
            onChange(value.slice(0, at) + text + value.slice(end));
            requestAnimationFrame(() => {
                field.current?.focus();
                field.current?.setSelectionRange(at + text.length, at + text.length);
            });
        },
        /** What's selected, such as the words that become a link. */
        selected: () =>
            field.current ? value.slice(field.current.selectionStart ?? 0, field.current.selectionEnd ?? 0) : '',
    };
}

/** One line of text that can say things about each person, such as a subject. */
export default function VariableField({
    label,
    hideLabel = false,
    value,
    onChange,
    source,
    error,
    placeholder,
    autoFocus,
}: {
    label: string;
    hideLabel?: boolean;
    value: string;
    onChange: (value: string) => void;
    source: VariableSource;
    error?: string;
    placeholder?: string;
    autoFocus?: boolean;
}) {
    const { field, insert, onFocus } = useInsert(value, onChange);

    return (
        <div className="flex flex-col gap-1.5">
            {!hideLabel && <span className="text-ui font-semibold text-ink-muted">{label}</span>}
            <div
                className={`flex h-10 items-center rounded-lg border bg-surface pr-1.5 focus-within:border-primary ${error ? 'border-bad' : 'border-line'}`}
            >
                <input
                    ref={field}
                    aria-label={label}
                    aria-invalid={error ? true : undefined}
                    value={value}
                    maxLength={998}
                    placeholder={placeholder}
                    autoFocus={autoFocus}
                    onFocus={onFocus}
                    onChange={(event) => onChange(event.target.value)}
                    className="h-full min-w-0 flex-1 border-0 bg-transparent px-2.5 text-base outline-none sm:text-sm"
                />
                <Variables source={source} onInsert={insert} />
            </div>
            {error && <span className="text-xs text-bad">{error}</span>}
        </div>
    );
}
