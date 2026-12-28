import { useState } from 'react';

import Icon from '@/components/ui/Icon';
import Info from '@/components/ui/Info';

interface Props {
    label: string;
    /** What the setting is now, in a few words. */
    value: React.ReactNode;
    info?: React.ReactNode;
    /** Something to press or read at the end of the row, for a setting that doesn't open. */
    action?: React.ReactNode;
    startOpen?: boolean;
    /** The controls, shown in place once the row is opened. */
    children?: React.ReactNode | ((close: () => void) => React.ReactNode);
}

/** One setting on one line. Stack several inside a flush Card or a SettingRows box. */
export default function SettingRow({ label, value, info, action, startOpen = false, children }: Props) {
    const [open, setOpen] = useState(startOpen);
    const toggle = () => setOpen(!open);

    return (
        <div className="border-b border-divider last:border-b-0">
            <div className="flex min-h-11 items-center gap-3 px-3.5 py-2 text-ui">
                <span className="flex flex-none items-center gap-1 font-semibold">
                    {label}
                    {info && <Info label={label}>{info}</Info>}
                </span>
                {children ? (
                    <button
                        type="button"
                        aria-expanded={open}
                        aria-label={`Change ${label}`}
                        onClick={toggle}
                        className="flex min-w-0 flex-1 cursor-pointer items-center justify-end gap-2 border-0 bg-transparent p-0 py-1 text-right text-ink-muted hover:text-ink"
                    >
                        <span className="min-w-0 truncate">{value}</span>
                        <Icon name={open ? 'chevron-up' : 'chevron-down'} className="size-4 flex-none" />
                    </button>
                ) : (
                    <span className="flex min-w-0 flex-1 items-center justify-end gap-2 text-right text-ink-muted">
                        <span className="min-w-0 truncate">{value}</span>
                        {action}
                    </span>
                )}
            </div>
            {children && open && (
                <div className="flex flex-col gap-3 px-3.5 pt-1 pb-3.5">
                    {typeof children === 'function' ? children(() => setOpen(false)) : children}
                </div>
            )}
        </div>
    );
}

export function SettingRows({ children }: { children: React.ReactNode }) {
    return <div className="rounded-control border border-line bg-surface">{children}</div>;
}
