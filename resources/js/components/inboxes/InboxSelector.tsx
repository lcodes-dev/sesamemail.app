import { Link, router } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import Icon from '@/components/ui/Icon';
import { Kbd } from '@/components/ui/primitives';
import { number } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { InboxKind } from '@/types';

export type InboxView = 'unread' | 'all' | 'open' | 'waiting' | 'closed' | 'spam' | 'drafts';
/** The views the inbox counts: all but closed, which only grows. */
export type CountedView = Exclude<InboxView, 'closed'>;

export interface InboxRow {
    id: string;
    name: string;
    address: string;
    kind: InboxKind;
    signature: string | null;
    unread: number;
}

export const kindTone: Record<InboxKind, string> = {
    support: 'bg-(--section-inbox)',
    shared: 'bg-(--section-senders)',
};

// Only what the open conversation needs to change, so the list keeps the pages already loaded.
export const paneProps = ['open', 'counts', 'inboxes', 'workspace'];

export default function InboxSelector({
    inbox,
    inboxes,
    canManage,
    onCreate,
}: {
    inbox?: InboxRow;
    inboxes: InboxRow[];
    canManage: boolean;
    onCreate: () => void;
}) {
    const { base } = useWorkspace();
    const [open, setOpen] = useState(false);
    const [find, setFind] = useState('');
    const [active, setActive] = useState(0);
    const box = useRef<HTMLDivElement>(null);
    const unread = inboxes.reduce((sum, row) => sum + row.unread, 0);
    const matching = inboxes.filter((row) =>
        `${row.name} ${row.address}`.toLowerCase().includes(find.trim().toLowerCase()),
    );
    const choices = [null, ...matching];

    const toggleOpen = () => {
        if (!open) {
            setFind('');
            setActive(0);
        }
        setOpen(!open);
    };

    const go = (row: InboxRow | null) => {
        setOpen(false);
        router.visit(row ? `${base}/inboxes?inbox=${row.id}` : `${base}/inboxes`);
    };

    useEffect(() => {
        if (!open) {
            return;
        }
        const close = (event: MouseEvent) => {
            if (!box.current?.contains(event.target as Node)) {
                setOpen(false);
            }
        };
        window.addEventListener('mousedown', close);
        return () => window.removeEventListener('mousedown', close);
    }, [open]);

    return (
        <div ref={box} className="relative min-w-0">
            <button
                type="button"
                aria-expanded={open}
                aria-haspopup="listbox"
                onClick={toggleOpen}
                className={`flex max-w-full cursor-pointer items-center gap-2.5 rounded-control border-0 px-1.5 py-1 text-left text-ink ${open ? 'bg-fill' : 'bg-transparent hover:bg-fill'}`}
            >
                <span
                    className={`grid size-7 shrink-0 place-items-center rounded-lg ${inbox ? kindTone[inbox.kind] : 'bg-(--section-inbox)'}`}
                >
                    <Icon name={inbox?.kind === 'shared' ? 'mail' : 'inbox'} className="size-4 text-bubble-ink" />
                </span>
                <span className="min-w-0">
                    <span className="flex items-center gap-1 font-display text-base leading-tight font-extrabold">
                        <span className="truncate">{inbox?.name ?? 'All inboxes'}</span>
                        <Icon
                            name={open ? 'chevron-up' : 'chevron-down'}
                            className="size-3.5 shrink-0 text-ink-muted"
                        />
                    </span>
                    <span className="block truncate text-xs text-ink-muted">
                        {inbox?.address ?? `${inboxes.length} inboxes · ${number(unread)} unread`}
                    </span>
                </span>
            </button>

            {open && (
                <div className="absolute top-full left-0 z-40 mt-1.5 w-[340px] overflow-hidden rounded-xl border border-line bg-surface shadow-float">
                    <div className="flex items-center gap-2 border-b border-line px-3">
                        <Icon name="search" className="size-3.5 text-ink-muted" />
                        <input
                            autoFocus
                            value={find}
                            onChange={(event) => {
                                setFind(event.target.value);
                                setActive(0);
                            }}
                            onKeyDown={(event) => {
                                if (event.key === 'Escape') {
                                    setOpen(false);
                                } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
                                    event.preventDefault();
                                    const move = event.key === 'ArrowDown' ? 1 : -1;
                                    setActive((active + move + choices.length) % choices.length);
                                } else if (event.key === 'Enter') {
                                    go(choices[active] ?? null);
                                } else if (/^[1-9]$/.test(event.key) && find === '') {
                                    event.preventDefault();
                                    const row = inboxes[Number(event.key) - 1];
                                    if (row) {
                                        go(row);
                                    }
                                }
                            }}
                            placeholder="Find an inbox…"
                            aria-label="Find an inbox"
                            className="h-10 min-w-0 flex-1 border-0 bg-transparent text-ui outline-none"
                        />
                        <Kbd>esc</Kbd>
                    </div>
                    <div role="listbox" className="max-h-[360px] overflow-auto p-1.5">
                        {choices.map((row, index) => (
                            <button
                                key={row?.id ?? 'all'}
                                type="button"
                                role="option"
                                aria-selected={row ? row.id === inbox?.id : !inbox}
                                onClick={() => go(row)}
                                onMouseEnter={() => setActive(index)}
                                className={`flex w-full cursor-pointer items-center gap-2.5 rounded-lg border-0 px-2 py-1.5 text-left text-ink ${index === active ? 'bg-fill' : 'bg-transparent'}`}
                            >
                                <span
                                    className={`grid size-7 shrink-0 place-items-center rounded-lg ${row ? kindTone[row.kind] : 'bg-fill'}`}
                                >
                                    <Icon
                                        name={row?.kind === 'shared' ? 'mail' : 'inbox'}
                                        className="size-4 text-bubble-ink"
                                    />
                                </span>
                                <span className="min-w-0 flex-1">
                                    <b className="block truncate text-ui font-semibold">{row?.name ?? 'All inboxes'}</b>
                                    <span className="block truncate text-xs text-ink-muted">
                                        {row ? `${row.address} · ${row.kind}` : `${inboxes.length} inboxes`}
                                    </span>
                                </span>
                                {(row ? row.unread : unread) > 0 && (
                                    <span className="rounded-full bg-ink px-1.5 text-[11px] leading-[18px] font-semibold text-page">
                                        {number(row ? row.unread : unread)}
                                    </span>
                                )}
                                {(row ? row.id === inbox?.id : !inbox) ? (
                                    <Icon name="check" className="size-4" />
                                ) : (
                                    row && index <= 9 && <Kbd>{index}</Kbd>
                                )}
                                {index === 0 && choices.length > 1 && (
                                    <span className="sr-only">then your inboxes</span>
                                )}
                            </button>
                        ))}
                        {matching.length === 0 && (
                            <p className="m-0 px-2 py-2 text-ui text-ink-muted">No inbox matches.</p>
                        )}
                    </div>
                    {canManage && (
                        <div className="border-t border-line p-1.5">
                            <button
                                type="button"
                                onClick={() => {
                                    setOpen(false);
                                    onCreate();
                                }}
                                className="flex w-full cursor-pointer items-center gap-2.5 rounded-lg border-0 bg-transparent px-2 py-1.5 text-left text-ui font-semibold text-ink hover:bg-fill"
                            >
                                <Icon name="plus" className="size-4 text-ink-muted" />
                                Create inbox
                            </button>
                            {inbox && (
                                <Link
                                    href={`${base}/inboxes/${inbox.id}/edit`}
                                    className="flex items-center gap-2.5 rounded-lg px-2 py-1.5 text-ui font-semibold text-ink no-underline hover:bg-fill hover:no-underline"
                                >
                                    <Icon name="settings" className="size-4 text-ink-muted" />
                                    {inbox.name} settings
                                </Link>
                            )}
                        </div>
                    )}
                    <div className="flex items-center gap-1.5 border-t border-line bg-page px-3 py-2 text-xs text-ink-muted">
                        <Kbd>↑</Kbd>
                        <Kbd>↓</Kbd> choose <span className="w-1.5" />
                        <Kbd>↵</Kbd> open <span className="w-1.5" />
                        <Kbd>1</Kbd>–<Kbd>{Math.min(inboxes.length, 9)}</Kbd> jump
                    </div>
                </div>
            )}
        </div>
    );
}
