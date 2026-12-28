import { useState } from 'react';

import Icon from '@/components/ui/Icon';
import Info from '@/components/ui/Info';

interface Props {
    label: React.ReactNode;
    /** The label in words, when it's more than text. */
    name?: string;
    /** What the setting is now, in a few words. */
    value?: React.ReactNode;
    info?: React.ReactNode;
    /** Something to press or read at the end of the row, for a setting that doesn't open. */
    action?: React.ReactNode;
    startOpen?: boolean;
    /** Set both to let the parent decide what's open, such as one row at a time. */
    open?: boolean;
    onToggle?: (open: boolean) => void;
    /** For a row that groups others: the label stands out and the value only sums up what's inside. */
    group?: boolean;
    /** Colours the value when the setting needs attention. */
    problem?: boolean;
    /** The controls, shown in place once the row is opened. */
    children?: React.ReactNode | ((close: () => void) => React.ReactNode);
}

/** Keeps one of a form's rows open at a time. */
export function useOpenRow(first: string | null = null) {
    const [row, setRow] = useState(first);

    return {
        row: (name: string) => ({ open: row === name, onToggle: (open: boolean) => setRow(open ? name : null) }),
        show: setRow,
    };
}

/** One setting on one line. Stack several inside a flush Card or a SettingRows box. */
export default function SettingRow({
    label,
    name = typeof label === 'string' ? label : '',
    value,
    info,
    action,
    startOpen = false,
    open: controlled,
    onToggle,
    group = false,
    problem = false,
    children,
}: Props) {
    const [opened, setOpened] = useState(startOpen);
    const open = controlled ?? opened;
    const setOpen = onToggle ?? setOpened;
    const toggle = () => setOpen(!open);

    return (
        <div className="border-b border-divider last:border-b-0">
            <div
                className={`relative flex min-h-11 items-center gap-3 px-3.5 py-2 text-ui ${children ? 'hover:bg-fill' : ''}`}
            >
                <span
                    className={`flex flex-none items-center gap-1 ${group ? 'font-semibold text-ink' : 'text-ink-muted'}`}
                >
                    {label}
                    {info && (
                        <span className="relative z-1 inline-flex">
                            <Info label={name}>{info}</Info>
                        </span>
                    )}
                </span>
                {children ? (
                    <button
                        type="button"
                        aria-expanded={open}
                        aria-label={group ? name : `Change ${name}`}
                        onClick={toggle}
                        className={`flex min-w-0 flex-1 cursor-pointer items-center justify-end gap-2 border-0 bg-transparent p-0 py-1 text-right after:absolute after:inset-0 ${group ? 'text-ink-muted' : 'font-semibold text-ink'}`}
                    >
                        <span className={`min-w-0 truncate ${problem ? 'text-bad' : ''}`}>
                            {group && open ? null : value}
                        </span>
                        <Icon name={open ? 'chevron-up' : 'chevron-down'} className="size-4 flex-none text-ink-muted" />
                    </button>
                ) : (
                    <span className="flex min-w-0 flex-1 items-center justify-end gap-2 text-right font-semibold text-ink">
                        <span className="min-w-0 truncate">{value}</span>
                        {action}
                    </span>
                )}
            </div>
            {children && open && (
                <div className={group ? 'border-t border-divider' : 'flex flex-col gap-3 px-3.5 pt-2 pb-3.5'}>
                    {typeof children === 'function' ? children(() => setOpen(false)) : children}
                </div>
            )}
        </div>
    );
}

export function SettingRows({ children }: { children: React.ReactNode }) {
    return <div className="flex-none overflow-hidden rounded-control border border-line bg-surface">{children}</div>;
}
