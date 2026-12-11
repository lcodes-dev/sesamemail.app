import { InfiniteScroll, Link, router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useMemo, useRef, useState } from 'react';

import AutoReply from '@/components/AutoReply';
import Button, { buttonClass } from '@/components/Button';
import ConversationPane, {
    Avatar,
    CustomerPanel,
    Kbd,
    type Member,
    type Pane,
    isShortcut,
    priorityLabel,
} from '@/components/ConversationPane';
import DeliveryChoice from '@/components/DeliveryChoice';
import Drawer from '@/components/Drawer';
import Icon from '@/components/Icon';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
import PriorityBars from '@/components/PriorityBars';
import AppLayout from '@/layouts/AppLayout';
import { number, when } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import InboxKindChoice from '@/components/InboxKindChoice';
import type { Conversation, InboxKind, Priority } from '@/types';

type View = 'unread' | 'all' | 'mine' | 'unassigned' | 'open' | 'waiting' | 'closed' | 'spam' | 'campaigns';

interface InboxRow {
    id: string;
    name: string;
    address: string;
    kind: InboxKind;
    unread: number;
}

interface Props {
    conversations: { data: Conversation[] };
    view: View;
    inboxes: InboxRow[];
    counts: Record<View, number>;
    members: Member[];
    open: Pane | null;
    domains: { id: string; name: string }[];
    update_permissions_url: string | null;
    can_manage: boolean;
}

/** An inbox's own sections: a shared inbox is in or archived, a support inbox is a ticket queue. */
const chips: Record<InboxKind, { view: View; label: string }[]> = {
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

const counted: View[] = ['all', 'unread', 'open', 'waiting', 'spam'];
const priorities: Priority[] = ['urgent', 'high', 'medium', 'low', 'none'];
const rank: Record<Priority, number> = { urgent: 0, high: 1, medium: 2, low: 3, none: 4 };
const kindTone: Record<InboxKind, string> = { support: 'bg-(--section-inbox)', shared: 'bg-(--section-senders)' };
// Only what the open conversation needs to change, so the list keeps the pages already loaded.
const paneProps = ['open', 'counts', 'inboxes', 'workspace'];

export default function Index(props: Props) {
    const { inboxes, domains, update_permissions_url, can_manage } = props;
    const query = useQuery();
    const [creating, setCreating] = useState(can_manage && query.get('add') !== null);
    const create = () => setCreating(true);
    const drawer = creating && (
        <CreateInbox domains={domains} updateUrl={update_permissions_url} onClose={() => setCreating(false)} />
    );

    if (inboxes.length === 0) {
        return (
            <AppLayout title="Inbox">
                <PageHeader title="Inbox" description="Email people send you, in one place" />
                <Empty domains={domains} updateUrl={update_permissions_url} canManage={can_manage} onCreate={create} />
                {drawer}
            </AppLayout>
        );
    }

    return (
        <AppLayout title={props.open ? props.open.conversation.subject : 'Inbox'} bleed>
            <Workspace {...props} onCreate={create} />
            {drawer}
        </AppLayout>
    );
}

function Workspace({
    conversations,
    view,
    inboxes,
    counts,
    members,
    open,
    can_manage,
    onCreate,
}: Props & { onCreate: () => void }) {
    const { base } = useWorkspace();
    const me = usePage().props.user?.id ?? '';
    const query = useQuery();
    const inbox = inboxes.find((row) => row.id === query.get('inbox'));
    const [customerOpen, setCustomerOpen] = useState(false);
    const [selected, setSelected] = useState<Set<string>>(new Set());
    const [searching, setSearching] = useState(query.get('q') !== null);
    const [opened, setOpened] = useState<Set<string>>(new Set());
    const rows = conversations.data;
    const at = rows.findIndex((row) => row.id === open?.conversation.id);

    const href = (changes: Record<string, string | null>) => {
        const params = new URLSearchParams(query);
        for (const [key, value] of Object.entries(changes)) {
            if (value === null || value === '') {
                params.delete(key);
            } else {
                params.set(key, value);
            }
        }
        return `${base}/inboxes?${params}`;
    };
    const filter = (changes: Record<string, string | null>) =>
        router.get(href({ ...changes, conversation: null }), {}, { preserveState: true, replace: true });
    const show = (conversation: Conversation | undefined) => {
        if (conversation) {
            setOpened((ids) => new Set(ids).add(conversation.id));
            router.get(
                href({ conversation: conversation.id }),
                {},
                {
                    only: paneProps,
                    preserveState: true,
                    preserveScroll: true,
                },
            );
        }
    };
    const step = {
        previous: at > 0 ? () => show(rows[at - 1]) : undefined,
        next: at < rows.length - 1 ? () => show(rows[at + 1]) : undefined,
    };

    useEffect(() => setSelected(new Set()), [view, inbox?.id]);

    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if (!isShortcut(event)) {
                return;
            }
            if (event.key === 'Escape' && selected.size > 0) {
                setSelected(new Set());
            } else if (event.key === '/') {
                event.preventDefault();
                setSearching(true);
            } else if (event.key === 'x' && open) {
                toggle(open.conversation.id);
            } else if ((event.key === 'j' || event.key === 'Enter') && !open) {
                event.preventDefault();
                show(rows[0]);
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    });

    const toggle = (id: string) =>
        setSelected((ids) => {
            const next = new Set(ids);
            if (!next.delete(id)) {
                next.add(id);
            }
            return next;
        });

    return (
        <div
            className={`grid h-full ${
                open && customerOpen
                    ? 'lg:grid-cols-[348px_minmax(0,1fr)_256px]'
                    : 'lg:grid-cols-[minmax(340px,432px)_minmax(0,1fr)]'
            }`}
        >
            <section
                className={`relative flex min-h-0 flex-col border-r border-line bg-surface ${open ? 'max-lg:hidden' : ''}`}
            >
                <ListHeader
                    inbox={inbox}
                    inboxes={inboxes}
                    view={view}
                    counts={counts}
                    canManage={can_manage}
                    searching={searching}
                    onSearch={setSearching}
                    onCreate={onCreate}
                    filter={filter}
                    href={href}
                />

                <div className="min-h-0 flex-1 overflow-auto">
                    <InfiniteScroll
                        data="conversations"
                        manual
                        next={({ loading, fetch, hasMore }) =>
                            hasMore && (
                                <div className="p-3 text-center">
                                    <Button variant="secondary" size="sm" onClick={fetch} disabled={loading}>
                                        {loading ? 'Loading…' : 'Load more'}
                                    </Button>
                                </div>
                            )
                        }
                    >
                        {rows.map((conversation) => (
                            <Row
                                key={conversation.id}
                                conversation={conversation}
                                support={inboxes.find((row) => row.id === conversation.inbox_id)?.kind === 'support'}
                                inboxName={inbox ? null : inboxes.find((row) => row.id === conversation.inbox_id)?.name}
                                current={conversation.id === open?.conversation.id}
                                read={opened.has(conversation.id)}
                                selecting={selected.size > 0}
                                selected={selected.has(conversation.id)}
                                onToggle={() => toggle(conversation.id)}
                                onOpen={() => setOpened((ids) => new Set(ids).add(conversation.id))}
                                href={href({ conversation: conversation.id })}
                            />
                        ))}
                    </InfiniteScroll>
                    {rows.length === 0 && (
                        <NothingHere
                            inbox={inbox}
                            inboxes={inboxes}
                            view={view}
                            counts={counts}
                            searched={query.get('q') !== null}
                            href={href}
                        />
                    )}
                </div>

                {selected.size > 0 ? (
                    <BulkBar
                        ids={[...selected]}
                        all={rows.length}
                        kinds={
                            new Set(
                                rows
                                    .filter((row) => selected.has(row.id))
                                    .map((row) => inboxes.find((other) => other.id === row.inbox_id)?.kind),
                            )
                        }
                        members={members}
                        me={me}
                        onSelectAll={() => setSelected(new Set(rows.map((row) => row.id)))}
                        onClear={() => setSelected(new Set())}
                    />
                ) : (
                    <footer className="flex items-center gap-1.5 border-t border-line px-3.5 py-2 text-xs text-ink-muted">
                        <Kbd>j</Kbd>
                        <Kbd>k</Kbd> move <span className="w-1.5" />
                        <Kbd>↵</Kbd> open <span className="w-1.5" />
                        <Kbd>x</Kbd> select
                        <span className="ml-auto">
                            {inbox?.kind === 'shared'
                                ? `${number(counts.all)} in inbox`
                                : `${number(inbox ? counts.open : counts.all)} open`}{' '}
                            · {number(counts.unread)} unread
                        </span>
                    </footer>
                )}
            </section>

            <section className={`min-h-0 min-w-0 bg-page ${open ? '' : 'max-lg:hidden'}`}>
                {open ? (
                    <ConversationPane
                        key={open.conversation.id}
                        pane={open}
                        members={members}
                        me={me}
                        customerOpen={customerOpen}
                        onToggleCustomer={() => setCustomerOpen(!customerOpen)}
                        onStep={step}
                    />
                ) : rows.length > 0 ? (
                    <UpNext rows={rows} inbox={inbox} inboxes={inboxes} counts={counts} me={me} onOpen={show} />
                ) : (
                    <div className="grid h-full place-items-center text-center text-[13px] text-ink-muted">
                        <div className="flex flex-col items-center gap-2">
                            <span className="grid size-11 place-items-center rounded-xl border border-dashed border-field">
                                <Icon name="chat" className="size-5" />
                            </span>
                            No conversation selected
                        </div>
                    </div>
                )}
            </section>

            {open && customerOpen && <CustomerPanel pane={open} onClose={() => setCustomerOpen(false)} />}
        </div>
    );
}

function ListHeader({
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
    view: View;
    counts: Props['counts'];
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
        `inline-flex h-7 shrink-0 items-center gap-1 rounded-full border px-2 text-[12.5px] font-semibold no-underline hover:no-underline ${
            active ? 'border-primary/50 bg-primary/15 text-ink' : 'border-line bg-surface text-ink-muted hover:text-ink'
        }`;
    const small =
        'h-7 cursor-pointer rounded-full border border-line bg-surface px-2 text-[12.5px] font-semibold text-ink outline-none';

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
                        className="min-w-0 flex-1 border-0 bg-transparent text-[13px] outline-none"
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

function InboxSelector({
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
    const go = (row: InboxRow | null) => {
        setOpen(false);
        router.visit(row ? `${base}/inboxes?inbox=${row.id}` : `${base}/inboxes`);
    };

    useEffect(() => {
        if (!open) {
            return;
        }
        setFind('');
        setActive(0);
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
                onClick={() => setOpen(!open)}
                className={`flex max-w-full cursor-pointer items-center gap-2.5 rounded-[10px] border-0 px-1.5 py-1 text-left text-ink ${open ? 'bg-fill' : 'bg-transparent hover:bg-fill'}`}
            >
                <span
                    className={`grid size-7 shrink-0 place-items-center rounded-lg ${inbox ? kindTone[inbox.kind] : 'bg-(--section-inbox)'}`}
                >
                    <Icon name={inbox?.kind === 'shared' ? 'mail' : 'inbox'} className="size-4 text-bubble-ink" />
                </span>
                <span className="min-w-0">
                    <span className="flex items-center gap-1 font-display text-[16px] leading-tight font-extrabold">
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
                            className="h-10 min-w-0 flex-1 border-0 bg-transparent text-[13.5px] outline-none"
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
                                    <b className="block truncate text-[13.5px] font-semibold">
                                        {row?.name ?? 'All inboxes'}
                                    </b>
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
                            <p className="m-0 px-2 py-2 text-[13px] text-ink-muted">No inbox matches.</p>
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
                                className="flex w-full cursor-pointer items-center gap-2.5 rounded-lg border-0 bg-transparent px-2 py-1.5 text-left text-[13.5px] font-semibold text-ink hover:bg-fill"
                            >
                                <Icon name="plus" className="size-4 text-ink-muted" />
                                Create inbox
                            </button>
                            {inbox && (
                                <Link
                                    href={`${base}/inboxes/${inbox.id}/edit`}
                                    className="flex items-center gap-2.5 rounded-lg px-2 py-1.5 text-[13.5px] font-semibold text-ink no-underline hover:bg-fill hover:no-underline"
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

function Row({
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
    onToggle: () => void;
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
                <input
                    type="checkbox"
                    checked={selected}
                    onChange={onToggle}
                    aria-label={`Select ${conversation.subject}`}
                    className={`size-4 cursor-pointer accent-primary ${selecting || selected ? '' : 'opacity-0 group-hover:opacity-100 focus:opacity-100'}`}
                />
                {unread && !selecting && (
                    <span
                        aria-label="Unread"
                        className="pointer-events-none absolute size-2 rounded-full bg-primary group-hover:opacity-0"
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
                    <span className={`truncate text-[13.5px] ${unread ? 'font-bold' : 'font-medium'}`}>{name}</span>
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
                <span className={`mt-0.5 block truncate text-[13.5px] ${unread ? 'font-bold' : 'font-normal'}`}>
                    {conversation.subject}
                </span>
                <span className="mt-0.5 flex items-center gap-2">
                    <span className="min-w-0 flex-1 truncate text-[12.5px] text-ink-muted">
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

function BulkBar({
    ids,
    all,
    kinds,
    members,
    me,
    onSelectAll,
    onClear,
}: {
    ids: string[];
    all: number;
    kinds: Set<InboxKind | undefined>;
    members: Member[];
    me: string;
    onSelectAll: () => void;
    onClear: () => void;
}) {
    const { base } = useWorkspace();
    const [assigning, setAssigning] = useState(false);
    const support = !kinds.has('shared');
    const shared = !kinds.has('support');
    const apply = (change: Record<string, string | boolean>) =>
        router.post(`${base}/conversation-batches`, { ids, ...change }, { preserveScroll: true, onSuccess: onClear });
    const action =
        'flex h-7 cursor-pointer items-center gap-1.5 rounded-md border-0 bg-transparent px-2 text-[13px] font-semibold text-page hover:bg-white/10';
    const ordered = useMemo(() => [...members].sort((a) => (a.id === me ? -1 : 0)), [members, me]);

    return (
        <div className="absolute inset-x-2.5 bottom-2.5 z-20 flex items-center gap-1 rounded-xl bg-ink px-2.5 py-1.5 text-page shadow-float">
            <span className="mr-1 flex items-center gap-2 text-[13px] font-semibold">
                <span className="grid size-4 place-items-center rounded bg-primary text-[10px] text-primary-ink">
                    −
                </span>
                {ids.length} selected
            </span>
            {ids.length < all && (
                <button
                    type="button"
                    onClick={onSelectAll}
                    className="mr-auto cursor-pointer border-0 bg-transparent px-1 text-[13px] font-semibold text-honey"
                >
                    Select all {all}
                </button>
            )}
            <span className="ml-auto flex items-center">
                {support && (
                    <span className="relative">
                        <button type="button" className={action} onClick={() => setAssigning(!assigning)}>
                            <Icon name="person" className="size-3.5" /> Assign
                        </button>
                        {assigning && (
                            <div className="absolute bottom-full left-0 mb-2 flex min-w-44 flex-col rounded-[10px] border border-line bg-surface p-1 text-ink shadow-float">
                                {ordered.map((member) => (
                                    <button
                                        key={member.id}
                                        type="button"
                                        onClick={() => apply({ assignee_id: member.id })}
                                        className="cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-[13px] font-semibold hover:bg-fill"
                                    >
                                        {member.id === me ? 'Me' : member.name}
                                    </button>
                                ))}
                                <button
                                    type="button"
                                    onClick={() => apply({ unassign: true })}
                                    className="cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-[13px] text-ink-muted hover:bg-fill"
                                >
                                    Unassign
                                </button>
                            </div>
                        )}
                    </span>
                )}
                <button type="button" className={action} onClick={() => apply({ status: 'closed' })}>
                    <Icon name={support ? 'check' : 'archive'} className="size-3.5" />
                    {support ? 'Close' : shared ? 'Archive' : 'Close'}
                </button>
                {!support && (
                    <button type="button" className={action} onClick={() => apply({ unread: false })}>
                        <Icon name="mail" className="size-3.5" /> Read
                    </button>
                )}
                <button type="button" className={action} onClick={() => apply({ status: 'spam' })}>
                    <Icon name="spam" className="size-3.5" /> Spam
                </button>
                <button type="button" aria-label="Clear selection" className={action} onClick={onClear}>
                    <Icon name="close" className="size-3.5" />
                </button>
            </span>
        </div>
    );
}

/** What to pick up next, while nothing is open. */
function UpNext({
    rows,
    inbox,
    inboxes,
    counts,
    me,
    onOpen,
}: {
    rows: Conversation[];
    inbox?: InboxRow;
    inboxes: InboxRow[];
    counts: Props['counts'];
    me: string;
    onOpen: (conversation: Conversation) => void;
}) {
    const support = inbox ? inbox.kind === 'support' : false;
    const urgent = rows.filter((row) => row.priority === 'urgent' && row.status === 'open').length;
    const next = support
        ? rows
              .filter((row) => row.status === 'open' && (row.assignee_id === null || row.assignee_id === me))
              .sort((a, b) => rank[a.priority] - rank[b.priority])
        : rows.filter((row) => row.unread);
    const where = inbox?.name ?? 'your inboxes';

    return (
        <div className="grid h-full place-items-center overflow-auto p-6">
            <div className="flex w-full max-w-[360px] flex-col items-center gap-2 text-center">
                <span className="grid size-[52px] place-items-center rounded-2xl bg-(--section-inbox)">
                    <Icon name="inbox" className="size-6 text-bubble-ink" />
                </span>
                <h2 className="m-0 mt-2 font-display text-xl font-extrabold">Nothing open</h2>
                <p className="m-0 text-[13.5px] text-ink-muted">
                    Pick a {support ? 'conversation' : 'message'} to read it and reply.
                    <br />
                    {counts.unread > 0 ? `${number(counts.unread)} unread in ${where}` : `Nothing unread in ${where}`}
                    {urgent > 0 ? `, ${urgent} urgent.` : '.'}
                </p>
                {next.length > 0 && (
                    <div className="mt-3 w-full overflow-hidden rounded-card border border-line bg-surface text-left shadow-card">
                        <div className="flex justify-between border-b border-line px-3.5 py-2 text-xs font-semibold text-ink-muted">
                            {support ? 'Up next for you' : 'Unread'}
                            <span>{support ? 'By priority' : 'Newest first'}</span>
                        </div>
                        {next.slice(0, 3).map((row, index) => (
                            <button
                                key={row.id}
                                type="button"
                                onClick={() => onOpen(row)}
                                className="flex w-full cursor-pointer items-center gap-3 border-0 border-b border-line bg-transparent px-3.5 py-2.5 text-left text-ink last:border-b-0 hover:bg-fill"
                            >
                                {support ? (
                                    <PriorityBars priority={row.priority} />
                                ) : (
                                    <span className="size-2 rounded-full bg-primary" />
                                )}
                                <span className="min-w-0 flex-1">
                                    <b className="block truncate text-[13.5px]">{row.subject}</b>
                                    <span className="block truncate text-xs text-ink-muted">
                                        {row.customer_name ?? row.customer_email}
                                        {support && ` · #${row.number}`}
                                        {!inbox &&
                                            ` · ${inboxes.find((other) => other.id === row.inbox_id)?.name}`} ·{' '}
                                        {when(row.last_message_at)}
                                    </span>
                                </span>
                                {index === 0 && <Kbd>↵</Kbd>}
                            </button>
                        ))}
                    </div>
                )}
                <p className="m-0 mt-2 flex items-center gap-1.5 text-xs text-ink-muted">
                    <Kbd>j</Kbd> open the first <span className="w-2" />
                    <Kbd>/</Kbd> search
                </p>
            </div>
        </div>
    );
}

function NothingHere({
    inbox,
    inboxes,
    view,
    counts,
    searched,
    href,
}: {
    inbox?: InboxRow;
    inboxes: InboxRow[];
    view: View;
    counts: Props['counts'];
    searched: boolean;
    href: (changes: Record<string, string | null>) => string;
}) {
    const { base } = useWorkspace();
    const queue = view === 'open' || (view === 'all' && inbox?.kind !== 'support');
    const others = inboxes.filter((row) => row.id !== inbox?.id && row.unread > 0);

    if (searched || !queue) {
        return (
            <p className="m-0 px-4 py-10 text-center text-[13.5px] text-ink-muted">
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
            <p className="m-0 text-[13px] text-ink-muted">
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

const nextLink =
    'flex items-center gap-2.5 rounded-control border border-line bg-surface px-3 py-2.5 text-[13.5px] font-semibold text-ink no-underline shadow-card hover:bg-fill hover:no-underline';

function Empty({
    domains,
    updateUrl,
    canManage,
    onCreate,
}: {
    domains: Props['domains'];
    updateUrl: string | null;
    canManage: boolean;
    onCreate: () => void;
}) {
    const { base } = useWorkspace();
    const domain = domains[0]?.name ?? 'acme.io';

    return (
        <section className="max-w-[640px] overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <div className="flex flex-col gap-3 p-4">
                <h2 className="m-0 font-display text-lg font-extrabold">Answer the email people send you</h2>
                <p className="m-0 text-ink-muted">
                    An inbox is an email address for your team. Messages sent to it show up here, and anyone on the team
                    can reply.
                </p>
                <div className="flex flex-col gap-1.5 rounded-[12px] bg-fill p-2.5">
                    <span className="px-1 text-xs font-semibold text-ink-muted">For example</span>
                    {[
                        ['support', 'customers asking for help'],
                        ['hello', 'replies to your newsletters and your contact form'],
                    ].map(([local, use]) => (
                        <div
                            key={local}
                            className="flex items-center gap-2.5 rounded-[10px] border border-line bg-surface px-2.5 py-2"
                        >
                            <span className="grid size-6 place-items-center rounded-full bg-(--section-inbox)">
                                <Icon name="inbox" className="size-3.5" />
                            </span>
                            <code className="font-mono text-[13px] font-semibold">
                                {local}@{domain}
                            </code>
                            <span className="text-[13px] text-ink-muted">· {use}</span>
                        </div>
                    ))}
                </div>
                {!canManage ? (
                    <p className="m-0 text-[13px]">Ask an owner, admin or developer to create an inbox.</p>
                ) : domains.length > 0 && updateUrl ? (
                    <UpdatePermissions url={updateUrl} />
                ) : domains.length > 0 ? (
                    <span>
                        <Button onClick={onCreate}>Create inbox</Button>
                    </span>
                ) : (
                    <p className="m-0 text-[13px]">
                        An inbox needs a verified domain.{' '}
                        <Link href={`${base}/identities?add=domain`} className="font-semibold text-ink">
                            Add a domain
                        </Link>{' '}
                        first.
                    </p>
                )}
            </div>
            <footer className="border-t border-line px-3.5 py-2.5 text-xs text-ink-muted">
                Email arrives through Amazon SES, in your own AWS account.
            </footer>
        </section>
    );
}

/** Receiving needs AWS permissions that stacks made from an older Sesame template don't have. */
function UpdatePermissions({ url }: { url: string }) {
    return (
        <div className="flex flex-col gap-2.5 rounded-[12px] bg-warn-bg p-3 text-[13px]">
            <p className="m-0">
                <b>First, let Sesame receive email in your AWS account.</b> Update the Sesame stack in the AWS console,
                then come back here. It takes about a minute.
            </p>
            <span>
                <a href={url} target="_blank" rel="noopener" className={buttonClass('secondary')}>
                    Update the Sesame stack ↗
                </a>
            </span>
        </div>
    );
}

function CreateInbox({
    domains,
    updateUrl,
    onClose,
}: {
    domains: Props['domains'];
    updateUrl: string | null;
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const form = useForm({
        name: '',
        local_part: '',
        identity_id: domains[0]?.id ?? '',
        kind: 'shared' as InboxKind,
        forwarded: true,
        direct: false,
        auto_reply: false,
        auto_reply_text: 'Thanks, we got your message (#{{conversation.number}}). We’ll reply soon.',
    });
    const domain = domains.find((choice) => choice.id === form.data.identity_id);
    const local = form.data.local_part.trim().toLowerCase() || 'support';
    const valid = form.data.name.trim() !== '' && form.data.local_part.trim() !== '' && domain !== undefined;
    const submit = () => valid && form.post(`${base}/inboxes`);
    const input =
        'h-10 rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary aria-invalid:border-bad sm:text-sm';

    return (
        <Drawer
            title="Create inbox"
            onClose={onClose}
            footer={
                !updateUrl && (
                    <>
                        <span className="text-[13px] text-ink-muted">
                            {form.data.forwarded
                                ? 'Next: forward your email, about two minutes'
                                : form.data.direct
                                  ? 'Next: add one DNS record'
                                  : 'Next: send a test'}
                        </span>
                        <Button onClick={submit} disabled={!valid || form.processing}>
                            Create and set up
                        </Button>
                    </>
                )
            }
        >
            {updateUrl ? (
                <UpdatePermissions url={updateUrl} />
            ) : domains.length === 0 ? (
                <p className="m-0">
                    An inbox needs a verified domain.{' '}
                    <Link href={`${base}/identities?add=domain`} className="font-semibold text-ink">
                        Add a domain
                    </Link>{' '}
                    first.
                </p>
            ) : (
                <form
                    className="flex flex-col gap-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        submit();
                    }}
                >
                    <label className="flex flex-col gap-1.5">
                        <span className="text-[13px] font-semibold">Name</span>
                        <input
                            autoFocus
                            value={form.data.name}
                            placeholder="Support"
                            onChange={(event) => {
                                const name = event.target.value;
                                const suggested = form.data.name.toLowerCase().replace(/[^a-z0-9.]/g, '');
                                form.setData((data) => ({
                                    ...data,
                                    name,
                                    local_part:
                                        data.local_part === '' || data.local_part === suggested
                                            ? name.toLowerCase().replace(/[^a-z0-9.]/g, '')
                                            : data.local_part,
                                }));
                            }}
                            aria-invalid={form.errors.name !== undefined}
                            className={input}
                        />
                        {form.errors.name && <span className="text-[13px] text-bad">{form.errors.name}</span>}
                    </label>

                    <div className="flex flex-col gap-1.5">
                        <span className="text-[13px] font-semibold">Email address people write to</span>
                        <div className="flex items-center gap-2">
                            <input
                                aria-label="Address"
                                autoCapitalize="none"
                                spellCheck={false}
                                value={form.data.local_part}
                                placeholder="support"
                                onChange={(event) => form.setData('local_part', event.target.value)}
                                aria-invalid={form.errors.local_part !== undefined}
                                className={`${input} min-w-0 flex-1`}
                            />
                            <span className="text-ink-muted">@</span>
                            <select
                                aria-label="Domain"
                                value={form.data.identity_id}
                                onChange={(event) => form.setData('identity_id', event.target.value)}
                                className={`${input} cursor-pointer`}
                            >
                                {domains.map((choice) => (
                                    <option key={choice.id} value={choice.id}>
                                        {choice.name}
                                    </option>
                                ))}
                            </select>
                        </div>
                        {(form.errors.local_part || form.errors.identity_id) && (
                            <span className="text-[13px] text-bad">
                                {form.errors.local_part ?? form.errors.identity_id}
                            </span>
                        )}
                    </div>

                    <DeliveryChoice
                        local={local}
                        domain={domain?.name ?? ''}
                        value={form.data.direct ? 'direct' : form.data.forwarded ? 'forward' : 'subdomain'}
                        onChange={(delivery) =>
                            form.setData((data) => ({
                                ...data,
                                forwarded: delivery === 'forward',
                                direct: delivery === 'direct',
                            }))
                        }
                    />

                    <InboxKindChoice value={form.data.kind} onChange={(kind) => form.setData('kind', kind)} />

                    {form.data.kind === 'support' && (
                        <AutoReply
                            enabled={form.data.auto_reply}
                            text={form.data.auto_reply_text}
                            onToggle={(enabled) => form.setData('auto_reply', enabled)}
                            onText={(text) => form.setData('auto_reply_text', text)}
                        />
                    )}
                </form>
            )}
        </Drawer>
    );
}
