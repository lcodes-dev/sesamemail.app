import { useEffect, useId, useMemo, useRef, useState } from 'react';

import Icon from '@/components/ui/Icon';

export interface SelectOption {
    value: string;
    label: string;
    detail?: string;
    group?: string;
}

interface Props {
    label: React.ReactNode;
    options: SelectOption[];
    value: string;
    onChange: (value: string) => void;
    searchable?: boolean;
    searchPlaceholder?: string;
    placeholder?: string;
    error?: string;
    hint?: React.ReactNode;
    disabled?: boolean;
    className?: string;
}

export default function Select({
    label,
    options,
    value,
    onChange,
    searchable = false,
    searchPlaceholder = 'Search…',
    placeholder = 'Select…',
    error,
    hint,
    disabled = false,
    className = '',
}: Props) {
    const id = useId();
    const listboxId = `${id}-listbox`;
    const rootRef = useRef<HTMLDivElement>(null);
    const triggerRef = useRef<HTMLButtonElement>(null);
    const searchRef = useRef<HTMLInputElement>(null);
    const optionRefs = useRef<(HTMLButtonElement | null)[]>([]);

    const [open, setOpen] = useState(false);
    const [openAbove, setOpenAbove] = useState(false);
    const [query, setQuery] = useState('');
    const [activeIndex, setActiveIndex] = useState(0);

    const selected = options.find((option) => option.value === value);

    const filtered = useMemo(() => {
        const q = query.trim().toLowerCase();
        if (!q) {
            return options;
        }
        return options.filter(
            (option) =>
                option.label.toLowerCase().includes(q) ||
                option.value.toLowerCase().includes(q) ||
                (option.detail?.toLowerCase().includes(q) ?? false) ||
                (option.group?.toLowerCase().includes(q) ?? false),
        );
    }, [options, query]);

    const close = (focusTrigger = false) => {
        setOpen(false);
        setQuery('');
        if (focusTrigger) {
            triggerRef.current?.focus();
        }
    };

    const toggle = () => {
        if (disabled) {
            return;
        }
        if (open) {
            close();
            return;
        }
        const rect = triggerRef.current?.getBoundingClientRect();
        if (rect) {
            const spaceBelow = window.innerHeight - rect.bottom;
            setOpenAbove(spaceBelow < 320 && rect.top > spaceBelow);
        }
        const currentIndex = options.findIndex((option) => option.value === value);
        setActiveIndex(currentIndex >= 0 ? currentIndex : 0);
        setOpen(true);
    };

    const pick = (option: SelectOption) => {
        onChange(option.value);
        close(true);
    };

    useEffect(() => {
        if (!open) {
            return;
        }
        if (searchable) {
            requestAnimationFrame(() => searchRef.current?.focus());
        }
        const onPointerDown = (event: MouseEvent) => {
            if (!rootRef.current?.contains(event.target as Node)) {
                close();
            }
        };
        document.addEventListener('mousedown', onPointerDown);
        return () => document.removeEventListener('mousedown', onPointerDown);
    }, [open, searchable]);

    useEffect(() => {
        if (!open) {
            return;
        }
        const clamped = Math.min(activeIndex, Math.max(filtered.length - 1, 0));
        if (clamped !== activeIndex) {
            setActiveIndex(clamped);
            return;
        }
        optionRefs.current[clamped]?.scrollIntoView({ block: 'nearest' });
    }, [open, activeIndex, filtered.length]);

    const onKeyDown = (event: React.KeyboardEvent) => {
        if (!open) {
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                toggle();
            }
            return;
        }

        switch (event.key) {
            case 'ArrowDown':
                event.preventDefault();
                setActiveIndex((index) => (filtered.length === 0 ? 0 : (index + 1) % filtered.length));
                break;
            case 'ArrowUp':
                event.preventDefault();
                setActiveIndex((index) =>
                    filtered.length === 0 ? 0 : (index - 1 + filtered.length) % filtered.length,
                );
                break;
            case 'Home':
                event.preventDefault();
                setActiveIndex(0);
                break;
            case 'End':
                event.preventDefault();
                setActiveIndex(Math.max(filtered.length - 1, 0));
                break;
            case 'Enter':
                if (filtered[activeIndex]) {
                    event.preventDefault();
                    pick(filtered[activeIndex]);
                }
                break;
            case 'Escape':
                event.preventDefault();
                close(true);
                break;
            case 'Tab':
                close();
                break;
        }
    };

    return (
        <div ref={rootRef} className={`flex flex-col gap-1.5 ${className}`} onKeyDown={onKeyDown}>
            <label id={`${id}-label`} htmlFor={id} className="text-ui font-semibold text-ink-muted">
                {label}
            </label>
            <div className="relative">
                <button
                    ref={triggerRef}
                    id={id}
                    type="button"
                    disabled={disabled}
                    role="combobox"
                    aria-haspopup="listbox"
                    aria-expanded={open}
                    aria-controls={open ? listboxId : undefined}
                    aria-labelledby={`${id}-label`}
                    aria-invalid={error ? true : undefined}
                    onClick={toggle}
                    className={`flex h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border bg-surface px-3 text-left text-base outline-none transition-colors disabled:cursor-not-allowed disabled:bg-fill sm:text-sm ${
                        error
                            ? 'border-bad'
                            : open
                              ? 'border-primary ring-2 ring-primary/20'
                              : 'border-line hover:border-field focus:border-primary'
                    }`}
                >
                    <span className="flex min-w-0 items-baseline gap-2 truncate">
                        {selected ? (
                            <>
                                <span className="truncate font-medium text-ink">{selected.label}</span>
                                {selected.detail && (
                                    <span className="shrink-0 font-mono text-xs text-ink-muted">{selected.detail}</span>
                                )}
                            </>
                        ) : (
                            <span className="text-ink-muted">{placeholder}</span>
                        )}
                    </span>
                    <Icon
                        name="chevron-down"
                        className={`size-4 shrink-0 text-ink-muted transition-transform duration-150 ${open ? 'rotate-180' : ''}`}
                    />
                </button>

                {open && (
                    <div
                        className={`absolute inset-x-0 z-30 overflow-hidden rounded-xl border border-line bg-surface shadow-float ${
                            openAbove ? 'bottom-full mb-1.5' : 'top-full mt-1.5'
                        }`}
                    >
                        {searchable && (
                            <div className="flex items-center gap-2 border-b border-line bg-subtle/60 px-3 py-2">
                                <Icon name="search" className="size-3.5 shrink-0 text-ink-muted" />
                                <input
                                    ref={searchRef}
                                    type="text"
                                    value={query}
                                    onChange={(event) => {
                                        setQuery(event.target.value);
                                        setActiveIndex(0);
                                    }}
                                    placeholder={searchPlaceholder}
                                    aria-label={searchPlaceholder}
                                    className="w-full border-0 bg-transparent p-0 text-ui text-ink outline-none placeholder:text-ink-muted"
                                />
                            </div>
                        )}
                        <div
                            id={listboxId}
                            role="listbox"
                            aria-labelledby={`${id}-label`}
                            className="max-h-72 overflow-y-auto p-1"
                        >
                            {filtered.length === 0 ? (
                                <div className="px-3 py-5 text-center text-ui text-ink-muted">No matching options</div>
                            ) : (
                                filtered.map((option, index) => {
                                    const isSelected = option.value === value;
                                    const isActive = index === activeIndex;
                                    const showGroup = option.group && option.group !== filtered[index - 1]?.group;

                                    return (
                                        <div key={option.value}>
                                            {showGroup && (
                                                <div className="px-2.5 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-ink-muted uppercase">
                                                    {option.group}
                                                </div>
                                            )}
                                            <button
                                                ref={(element) => {
                                                    optionRefs.current[index] = element;
                                                }}
                                                type="button"
                                                role="option"
                                                aria-selected={isSelected}
                                                onMouseEnter={() => setActiveIndex(index)}
                                                onClick={() => pick(option)}
                                                className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border-0 px-2.5 py-2 text-left text-ui transition-colors ${
                                                    isSelected
                                                        ? 'bg-honey/45 font-semibold text-ink dark:bg-primary/20'
                                                        : isActive
                                                          ? 'bg-fill text-ink'
                                                          : 'bg-transparent text-ink hover:bg-fill'
                                                }`}
                                            >
                                                <span className="flex min-w-0 items-baseline gap-2">
                                                    <span className="truncate">{option.label}</span>
                                                    {option.detail && (
                                                        <span className="shrink-0 font-mono text-xs text-ink-muted">
                                                            {option.detail}
                                                        </span>
                                                    )}
                                                </span>
                                                {isSelected && (
                                                    <Icon name="check" className="size-4 shrink-0 text-accent" />
                                                )}
                                            </button>
                                        </div>
                                    );
                                })
                            )}
                        </div>
                    </div>
                )}
            </div>
            {error ? (
                <span className="text-xs text-bad">{error}</span>
            ) : (
                hint && <span className="text-xs text-ink-muted">{hint}</span>
            )}
        </div>
    );
}
