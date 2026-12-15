import { Link, router } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { priorityLabel } from '@/components/inboxes/ConversationPane';
import InboxSelector, { type InboxRow, type InboxView, paneProps } from '@/components/inboxes/InboxSelector';
import PriorityBars from '@/components/inboxes/PriorityBars';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import { Avatar } from '@/components/ui/primitives';
import { number, when } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Conversation, InboxKind, Priority } from '@/types';

/** An inbox's own sections: a shared inbox is in or archived, a support inbox is a ticket queue. */
const chips: Record<InboxKind, { view: InboxView; label: string }[]> = {
    shared: [
        { view: 'all', label: 'Inbox' },
        { view: 'unread', label: 'Unread' },
        { view: 'closed', label: 'Archived' },
        { view: 'spam', label: 'Spam' },
    ],
    support: [
        { view: 'open', label: 'Open' },
        { view: 'waiting', label: 'Waiting' },
        { view: 'closed', label: 'Closed' },
        { view: 'spam', label: 'Spam' },
    ],
};

const counted: InboxView[] = ['all', 'unread', 'open', 'waiting', 'spam'];
const priorities: Priority[] = ['urgent', 'high', 'medium', 'low', 'none'];
const nextLink =
    'flex items-center gap-2.5 rounded-control border border-line bg-surface px-3 py-2.5 text-ui font-semibold text-ink no-underline shadow-card hover:bg-fill hover:no-underline';

export function ListHeader({
    inbox,
    inboxes,
    view,
    counts,
    canManage,
    searching,
    onSearch,
    onCreate,
    filter,
    href,
}: {
    inbox?: InboxRow;
    inboxes: InboxRow[];
    view: InboxView;
    counts: Record<InboxView, number>;
    canManage: boolean;
    searching: boolean;
    onSearch: (open: boolean) => void;
    onCreate: () => void;
    filter: (changes: Record<string, string | null>) => void;
    href: (changes: Record<string, string | null>) => string;
}) {
    const { base } = useWorkspace();
    const query = useQuery();
    const [search, setSearch] = useState(query.get('q') ?? '');
    const field = useRef<HTMLInputElement>(null);
    const sort = query.get('sort') ?? 'newest';
    const chip = (active: boolean) =>
        `inline-flex h-7 shrink-0 items-center gap-1 rounded-full border px-2 text-ui font-semibold no-underline hover:no-underline ${
            active ? 'border-primary/50 bg-primary/15 text-ink' : 'border-line bg-surface text-ink-muted hover:text-ink'
        }`;
    const small =
        'h-7 cursor-pointer rounded-full border border-line bg-surface px-2 text-ui font-semibold text-ink outline-none';

    useEffect(() => {
        if (searching) {
            field.current?.focus();
        }
    }, [searching]);

    return (
        <header className="flex flex-col gap-2.5 border-b border-line px-3.5 pt-3 pb-2.5">
            <div className="flex items-center gap-1">
                <InboxSelector inbox={inbox} inboxes={inboxes} canManage={canManage} onCreate={onCreate} />
                <button
                    type="button"
                    aria-label="Search conversations"
                    title="Search ( / )"
                    onClick={() => onSearch(!searching)}
                    className="ml-auto grid size-8 cursor-pointer place-items-center rounded-lg border-0 bg-transparent text-ink-muted hover:bg-fill hover:text-ink"
                >
                    <Icon name="search" className="size-4" />
                </button>
                <button
                    type="button"
                    aria-label={sort === 'oldest' ? 'Oldest first' : 'Newest first'}
                    title={sort === 'oldest' ? 'Oldest first' : 'Newest first'}
                    onClick={() => filter({ sort: sort === 'oldest' ? null : 'oldest' })}
                    className={`grid size-8 cursor-pointer place-items-center rounded-lg border-0 hover:bg-fill hover:text-ink ${sort === 'oldest' ? 'bg-fill text-ink' : 'bg-transparent text-ink-muted'}`}
                >
                    <Icon name="sort" className="size-4" />
                </button>
                <Menu
                    label="Inbox options"
                    items={[
                        ...(canManage ? [{ label: 'Create inbox', onSelect: onCreate }] : []),
                        ...(canManage && inbox
                            ? [
                                  {
                                      label: `${inbox.name} settings`,
                                      onSelect: () => router.visit(`${base}/inboxes/${inbox.id}/edit`),
                                  },
                              ]
                            : []),
                        { label: 'Saved replies', onSelect: () => router.visit(`${base}/saved-replies`) },
                    ]}
                />
            </div>

            {searching && (
                <form
                    onSubmit={(event) => {
                        event.preventDefault();
                        filter({ q: search.trim() });
                    }}
                    className="flex h-8 items-center gap-1.5 rounded-lg border border-line bg-page px-2"
                >
                    <Icon name="search" className="size-3.5 text-ink-muted" />
                    <input
                        ref={field}
                        type="search"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Escape') {
                                setSearch('');
                                onSearch(false);
                                if (query.get('q') !== null) {
                                    filter({ q: null });
                                }
                            }
                        }}
                        placeholder="Search subject, name or email"
                        aria-label="Search conversations"
                        className="min-w-0 flex-1 border-0 bg-transparent text-ui outline-none"
                    />
                </form>
            )}

            {inbox && (
                <div className="flex flex-wrap items-center gap-1">
                    {chips[inbox.kind].map(({ view: target, label }) => (
                        <Link
                            key={target}
                            href={href({ view: target, conversation: null })}
                            preserveState
                            className={chip(view === target)}
                        >
                            {label}
                            {counted.includes(target) && counts[target] > 0 && (
                                <span className="font-normal">{number(counts[target])}</span>
                            )}
                        </Link>
                    ))}
                    <span className="ml-auto flex shrink-0 items-center gap-1">
                        {inbox.kind === 'support' ? (
                            <>
                                <select
                                    aria-label="Assignee"
                                    value={query.get('assignee') ?? ''}
                                    onChange={(event) => filter({ assignee: event.target.value })}
                                    className={small}
                                >
                                    <option value="">Anyone</option>
                                    <option value="mine">Mine</option>
                                    <option value="unassigned">Unassigned</option>
                                </select>
                                <label
                                    className={`${small} relative flex items-center gap-1`}
                                    title={
                                        query.get('priority')
                                            ? priorityLabel(query.get('priority') as Priority)
                                            : 'Any priority'
                                    }
                                >
                                    <PriorityBars priority={(query.get('priority') as Priority | null) ?? 'high'} />
                                    <Icon name="chevron-down" className="size-3 text-ink-muted" />
                                    <select
                                        aria-label="Priority"
                                        value={query.get('priority') ?? ''}
                                        onChange={(event) => filter({ priority: event.target.value })}
                                        className="absolute inset-0 cursor-pointer opacity-0"
                                    >
                                        <option value="">Any priority</option>
                                        {priorities.map((priority) => (
                                            <option key={priority} value={priority}>
                                                {priorityLabel(priority)}
                                            </option>
                                        ))}
                                    </select>
                                </label>
                            </>
                        ) : null}
                    </span>
                </div>
            )}
        </header>
    );
}

export function Row({
    conversation,
    support,
    inboxName,
    current,
    read,
    selecting,
    selected,
    onToggle,
    onOpen,
    href,
}: {
    conversation: Conversation;
    support: boolean;
    inboxName?: string | null;
    current: boolean;
    read: boolean;
    selecting: boolean;
    selected: boolean;
    onToggle?: () => void;
    onOpen: () => void;
    href: string;
}) {
    const unread = conversation.unread && !read && !current;
    const name = conversation.customer_name ?? conversation.customer_email;

    return (
        <div
            className={`group relative grid grid-cols-[18px_minmax(0,1fr)] gap-x-2.5 border-b border-line py-3 pr-3.5 pl-3.5 ${
                selected ? 'bg-primary/15' : current ? 'bg-fill' : 'hover:bg-fill/60'
            }`}
        >
            {current && <span className="absolute inset-y-0 left-0 w-[3px] bg-primary" />}
            <span className="relative flex h-5 items-center justify-center">
                {onToggle && (
                    <input
                        type="checkbox"
                        checked={selected}
                        onChange={onToggle}
                        aria-label={`Select ${conversation.subject}`}
                        className={`size-4 cursor-pointer accent-primary ${selecting || selected ? '' : 'opacity-0 group-hover:opacity-100 focus:opacity-100'}`}
                    />
                )}
                {unread && !selecting && (
                    <span
                        aria-label="Unread"
                        className={`pointer-events-none absolute size-2 rounded-full bg-primary ${onToggle ? 'group-hover:opacity-0' : ''}`}
                    />
                )}
            </span>
            <Link
                href={href}
                only={paneProps}
                preserveState
                preserveScroll
                onClick={onOpen}
                className="min-w-0 text-ink no-underline after:absolute after:inset-0 after:left-9 hover:no-underline"
            >
                <span className="flex items-center gap-2">
                    {support && <PriorityBars priority={conversation.priority} />}
                    <span className={`truncate text-ui ${unread ? 'font-bold' : 'font-medium'}`}>{name}</span>
                    {inboxName && <span className="shrink-0 truncate text-xs text-ink-muted">· {inboxName}</span>}
                    <span className="ml-auto flex shrink-0 items-center gap-1 text-xs">
                        {conversation.last_from_us && (
                            <span className="flex items-center gap-1 text-ink-muted" title="You replied last">
                                <Icon name="reply" className="size-3" />
                                {!support && 'You'}
                            </span>
                        )}
                        <span className={unread ? 'font-bold text-ink' : 'text-ink-muted'}>
                            {when(conversation.last_message_at)}
                        </span>
                    </span>
                </span>
                <span className={`mt-0.5 block truncate text-ui ${unread ? 'font-bold' : 'font-normal'}`}>
                    {conversation.subject}
                </span>
                <span className="mt-0.5 flex items-center gap-2">
                    <span className="min-w-0 flex-1 truncate text-ui text-ink-muted">
                        {conversation.campaign && <b className="font-semibold">{conversation.campaign.name} · </b>}
                        {conversation.last_from_us && 'You: '}
                        {conversation.preview}
                    </span>
                    {support && conversation.assignee && (
                        <span title={conversation.assignee.name}>
                            <Avatar
                                name={conversation.assignee.name}
                                size="size-5 text-[9px]"
                                tone="bg-(--section-overview)"
                            />
                        </span>
                    )}
                </span>
            </Link>
        </div>
    );
}

export function NothingHere({
    inbox,
    inboxes,
    view,
    counts,
    searched,
    href,
}: {
    inbox?: InboxRow;
    inboxes: InboxRow[];
    view: InboxView;
    counts: Record<InboxView, number>;
    searched: boolean;
    href: (changes: Record<string, string | null>) => string;
}) {
    const { base } = useWorkspace();
    const queue = view === 'open' || (view === 'all' && inbox?.kind !== 'support');
    const others = inboxes.filter((row) => row.id !== inbox?.id && row.unread > 0);

    if (searched || !queue) {
        return (
            <p className="m-0 px-4 py-10 text-center text-ui text-ink-muted">
                {searched ? 'No conversations match.' : 'Nothing here.'}
            </p>
        );
    }

    return (
        <div className="flex flex-col items-center gap-2 px-8 py-16 text-center">
            <span className="seed grid size-12 place-items-center bg-(--section-inbox)">
                <Icon name="check" className="size-5 text-bubble-ink" />
            </span>
            <h2 className="m-0 mt-2 font-display text-lg font-extrabold">
                Nothing {inbox?.kind === 'support' ? 'open' : 'new'} in {inbox?.name ?? 'your inboxes'}. Nice.
            </h2>
            <p className="m-0 text-ui text-ink-muted">
                {inbox ? `New mail to ${inbox.address} lands here.` : 'New mail to any of your inboxes lands here.'}
            </p>
            <div className="mt-3 flex w-full max-w-[300px] flex-col gap-1.5">
                {inbox?.kind === 'support' && counts.waiting > 0 && (
                    <Link href={href({ view: 'waiting', conversation: null })} className={nextLink}>
                        <Icon name="clock" className="size-4 text-ink-muted" />
                        Waiting on customers
                        <span className="ml-auto text-xs text-ink-muted">{number(counts.waiting)}</span>
                    </Link>
                )}
                {others.slice(0, 2).map((row) => (
                    <Link key={row.id} href={`${base}/inboxes?inbox=${row.id}`} className={nextLink}>
                        <Icon name="inbox" className="size-4 text-ink-muted" />
                        Unread in {row.name}
                        <span className="ml-auto text-xs text-ink-muted">{number(row.unread)}</span>
                    </Link>
                ))}
            </div>
        </div>
    );
}
