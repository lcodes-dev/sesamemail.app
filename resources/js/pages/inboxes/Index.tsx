import { InfiniteScroll, Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import AutoReply from '@/components/AutoReply';
import Button, { buttonClass } from '@/components/Button';
import DeliveryChoice from '@/components/DeliveryChoice';
import Drawer from '@/components/Drawer';
import Icon from '@/components/Icon';
import PageHeader from '@/components/PageHeader';
import Pill from '@/components/Pill';
import PriorityBars from '@/components/PriorityBars';
import AppLayout from '@/layouts/AppLayout';
import { initials } from '@/components/Shell';
import { number, when } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import InboxKindChoice from '@/components/InboxKindChoice';
import type { Conversation, ConversationStatus, InboxKind, Priority } from '@/types';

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
    domains: { id: string; name: string }[];
    update_permissions_url: string | null;
    can_manage: boolean;
}

type ViewLink = { view: View; label: string };

const everywhere: ViewLink[] = [
    { view: 'unread', label: 'Unread' },
    { view: 'all', label: 'All' },
    { view: 'closed', label: 'Done' },
    { view: 'spam', label: 'Spam' },
];

/** What one inbox can be narrowed to: a shared inbox is just in or archived, a support inbox is a ticket queue. */
const within: Record<InboxKind, ViewLink[]> = {
    shared: [
        { view: 'all', label: 'Inbox' },
        { view: 'unread', label: 'Unread' },
        { view: 'closed', label: 'Archived' },
    ],
    support: [
        { view: 'all', label: 'All' },
        { view: 'mine', label: 'Mine' },
        { view: 'unassigned', label: 'Unassigned' },
        { view: 'open', label: 'Open' },
        { view: 'waiting', label: 'Waiting' },
        { view: 'closed', label: 'Closed' },
    ],
};

const statusLabels: Record<ConversationStatus, string> = {
    open: 'Open',
    waiting: 'Waiting',
    closed: 'Closed',
    spam: 'Spam',
};

const statusTones = { open: 'warn', waiting: 'neutral', closed: 'ok', spam: 'bad' } as const;

const priorities: Priority[] = ['urgent', 'high', 'medium', 'low', 'none'];

export default function Index({
    conversations,
    view,
    inboxes,
    counts,
    domains,
    update_permissions_url,
    can_manage,
}: Props) {
    const query = useQuery();
    const [creating, setCreating] = useState(can_manage && query.get('add') !== null);

    return (
        <AppLayout title="Inbox">
            <PageHeader
                title="Inbox"
                description={
                    inboxes.length > 0
                        ? 'Email sent to your inboxes, in one place'
                        : 'Email people send you, in one place'
                }
                actions={
                    can_manage && inboxes.length > 0 && <Button onClick={() => setCreating(true)}>Create inbox</Button>
                }
            />

            {inboxes.length === 0 ? (
                <Empty
                    domains={domains}
                    updateUrl={update_permissions_url}
                    canManage={can_manage}
                    onCreate={() => setCreating(true)}
                />
            ) : (
                <div className="grid items-start gap-3 lg:grid-cols-[196px_minmax(0,1fr)]">
                    <Views view={view} counts={counts} inboxes={inboxes} canManage={can_manage} />
                    <Conversations conversations={conversations} view={view} counts={counts} inboxes={inboxes} />
                </div>
            )}

            {creating && (
                <CreateInbox domains={domains} updateUrl={update_permissions_url} onClose={() => setCreating(false)} />
            )}
        </AppLayout>
    );
}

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

function Views({
    view,
    counts,
    inboxes,
    canManage,
}: {
    view: View;
    counts: Props['counts'];
    inboxes: InboxRow[];
    canManage: boolean;
}) {
    const { base } = useWorkspace();
    const query = useQuery();
    const inbox = query.get('inbox');
    const link = (params: Record<string, string>) => `${base}/inboxes?${new URLSearchParams(params)}`;
    const item =
        'flex min-h-9 items-center gap-2 rounded-[10px] px-2.5 text-[13.5px] font-semibold text-ink no-underline';
    const selected = 'bg-surface shadow-card';

    return (
        <nav className="flex flex-col gap-0.5 max-lg:flex-row max-lg:flex-wrap" aria-label="Views">
            {everywhere.map(({ view: target, label }) => (
                <Link
                    key={target}
                    href={link({ view: target })}
                    className={`${item} ${view === target && !inbox ? selected : 'hover:bg-fill'}`}
                >
                    {label}
                    <span className="ml-auto text-xs text-ink-muted">
                        {(target === 'unread' || target === 'all') && counts[target] > 0 && number(counts[target])}
                    </span>
                </Link>
            ))}
            {counts.campaigns > 0 && (
                <Link
                    href={link({ view: 'campaigns' })}
                    className={`${item} ${view === 'campaigns' && !inbox ? selected : 'hover:bg-fill'}`}
                >
                    Campaign replies
                    <span className="ml-auto text-xs text-ink-muted">{number(counts.campaigns)}</span>
                </Link>
            )}

            <span className="mt-3 px-2.5 pb-1 text-xs font-semibold text-ink-muted max-lg:hidden">Inboxes</span>
            {inboxes.map((row) => (
                <div key={row.id} className="flex flex-col">
                    <div
                        className={`group flex items-center rounded-[10px] ${inbox === row.id && view === 'all' ? selected : 'hover:bg-fill'}`}
                    >
                        <Link
                            href={link({ view: 'all', inbox: row.id })}
                            className="flex min-w-0 flex-1 flex-col px-2.5 py-1.5 text-ink no-underline"
                        >
                            <span
                                className={`truncate text-[13.5px] ${row.unread > 0 ? 'font-bold' : 'font-semibold'}`}
                            >
                                {row.name}
                            </span>
                            <span className="truncate text-xs text-ink-muted">
                                {row.kind === 'support' ? 'Support · ' : ''}
                                {row.address}
                            </span>
                        </Link>
                        <span className="px-1 text-xs font-semibold text-ink">
                            {row.unread > 0 && number(row.unread)}
                        </span>
                        {canManage && (
                            <Link
                                href={`${base}/inboxes/${row.id}/edit`}
                                aria-label={`${row.name} settings`}
                                title="Inbox settings"
                                className="mr-1.5 grid size-7 place-items-center rounded-lg text-ink-muted opacity-0 group-hover:opacity-100 hover:bg-surface focus:opacity-100"
                            >
                                <Icon name="settings" className="size-4" />
                            </Link>
                        )}
                    </div>
                    {inbox === row.id && (
                        <div className="mt-0.5 ml-3 flex flex-col gap-0.5 border-l border-line pl-2 max-lg:hidden">
                            {within[row.kind]
                                .filter(({ view: target }) => target !== 'all')
                                .map(({ view: target, label }) => (
                                    <Link
                                        key={target}
                                        href={link({ view: target, inbox: row.id })}
                                        className={`flex min-h-8 items-center rounded-lg px-2 text-[13px] font-semibold no-underline ${
                                            view === target ? `${selected} text-ink` : 'text-ink-muted hover:bg-fill'
                                        }`}
                                    >
                                        {label}
                                    </Link>
                                ))}
                        </div>
                    )}
                </div>
            ))}
        </nav>
    );
}

function Conversations({
    conversations,
    view,
    counts,
    inboxes,
}: {
    conversations: Props['conversations'];
    view: View;
    counts: Props['counts'];
    inboxes: InboxRow[];
}) {
    const { base } = useWorkspace();
    const query = useQuery();
    const [search, setSearch] = useState(query.get('q') ?? '');
    const inbox = inboxes.find((row) => row.id === query.get('inbox'));
    const support = inbox?.kind === 'support';
    const kinds = new Map(inboxes.map((row) => [row.id, row.kind]));
    const label = (inbox ? within[inbox.kind] : everywhere).find((item) => item.view === view)?.label;
    const title = inbox
        ? view === 'all'
            ? inbox.name
            : `${inbox.name} · ${label ?? view}`
        : view === 'campaigns'
          ? 'Campaign replies'
          : (label ?? statusLabels[view as ConversationStatus]);
    const filter = (changes: Record<string, string>) => {
        const params: Record<string, string> = { ...Object.fromEntries(query.entries()), view, ...changes };
        router.get(`${base}/inboxes`, Object.fromEntries(Object.entries(params).filter(([, value]) => value !== '')), {
            preserveState: true,
            replace: true,
        });
    };
    const select =
        'h-8 cursor-pointer rounded-lg border border-line bg-surface px-2 text-[13px] font-semibold text-ink outline-none';

    return (
        <section className="overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <header className="flex flex-wrap items-center gap-2 border-b border-line px-3.5 py-2.5">
                <h2 className="m-0 mr-auto flex items-center gap-2 text-[14.5px]">
                    {title}
                    {!inbox && counts[view] > 0 && (
                        <span className="rounded-full bg-fill px-2 text-xs text-ink-muted">{number(counts[view])}</span>
                    )}
                </h2>
                <form
                    onSubmit={(event) => {
                        event.preventDefault();
                        filter({ q: search });
                    }}
                    className="flex h-8 items-center gap-1.5 rounded-lg border border-line px-2"
                >
                    <Icon name="search" className="size-3.5 text-ink-muted" />
                    <input
                        type="search"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                        placeholder="Search conversations"
                        aria-label="Search conversations"
                        className="w-40 border-0 bg-transparent text-[13px] outline-none"
                    />
                </form>
                <select
                    aria-label="Inbox"
                    value={query.get('inbox') ?? ''}
                    onChange={(event) => filter({ inbox: event.target.value })}
                    className={select}
                >
                    <option value="">All inboxes</option>
                    {inboxes.map((row) => (
                        <option key={row.id} value={row.id}>
                            {row.name}
                        </option>
                    ))}
                </select>
                {support && (
                    <select
                        aria-label="Priority"
                        value={query.get('priority') ?? ''}
                        onChange={(event) => filter({ priority: event.target.value })}
                        className={select}
                    >
                        <option value="">Any priority</option>
                        {priorities.map((priority) => (
                            <option key={priority} value={priority}>
                                {priority === 'none'
                                    ? 'No priority'
                                    : priority.charAt(0).toUpperCase() + priority.slice(1)}
                            </option>
                        ))}
                    </select>
                )}
            </header>

            <InfiniteScroll
                data="conversations"
                manual
                next={({ loading, fetch, hasMore }) =>
                    hasMore && (
                        <div className="border-t border-line p-3 text-center">
                            <Button variant="secondary" onClick={fetch} disabled={loading}>
                                {loading ? 'Loading…' : 'Load more'}
                            </Button>
                        </div>
                    )
                }
            >
                {conversations.data.map((conversation) => (
                    <Row
                        key={conversation.id}
                        conversation={conversation}
                        support={kinds.get(conversation.inbox_id) === 'support'}
                    />
                ))}
            </InfiniteScroll>

            {conversations.data.length === 0 ? (
                <p className="m-0 px-3.5 py-6 text-center text-ink-muted">
                    {query.get('q')
                        ? 'No conversations match.'
                        : view === 'unread'
                          ? 'You’re all caught up.'
                          : 'Nothing here.'}
                </p>
            ) : (
                support && (
                    <footer className="border-t border-line px-3.5 py-2.5 text-xs text-ink-muted">
                        Replying to a support conversation moves it to Waiting until the customer writes back.
                    </footer>
                )
            )}
        </section>
    );
}

function Row({ conversation, support }: { conversation: Conversation; support: boolean }) {
    const { base } = useWorkspace();
    const weight = conversation.unread ? 'font-bold' : 'font-medium';

    return (
        <Link
            href={`${base}/conversations/${conversation.id}`}
            className={`grid grid-cols-[14px_28px_minmax(0,150px)_minmax(0,1fr)_auto] items-center gap-x-2 border-b border-line px-3.5 py-2.5 text-ink no-underline last:border-b-0 hover:bg-fill hover:no-underline max-md:grid-cols-[14px_28px_minmax(0,1fr)_auto] ${conversation.unread ? '' : 'bg-subtle/40'}`}
        >
            <span
                className={`size-2 rounded-full ${conversation.unread ? 'bg-primary' : ''}`}
                aria-label={conversation.unread ? 'Unread' : undefined}
            />
            {support ? <PriorityBars priority={conversation.priority} /> : <span />}
            <span className="min-w-0 max-md:hidden">
                <b className={`block truncate ${weight}`}>
                    {conversation.customer_name ?? conversation.customer_email}
                </b>
                <small className="block truncate text-xs text-ink-muted">{conversation.customer_email}</small>
            </span>
            <span className="min-w-0">
                <b className={`block truncate ${weight}`}>{conversation.subject}</b>
                <small className="flex min-w-0 items-center gap-1.5 text-xs text-ink-muted">
                    {conversation.campaign && (
                        <span className="inline-flex shrink-0 items-center gap-1 rounded-md border border-line bg-(--section-campaigns)/40 px-1.5 font-semibold text-ink">
                            <Icon name="campaigns" className="size-3" />
                            {conversation.campaign.name}
                        </span>
                    )}
                    <span className="truncate">
                        {conversation.last_from_us && 'You: '}
                        {conversation.preview}
                    </span>
                </small>
            </span>
            <span className="flex items-center gap-2.5 text-xs whitespace-nowrap">
                {support && (
                    <>
                        <code className="font-mono text-ink-muted max-sm:hidden">#{conversation.number}</code>
                        <Pill tone={statusTones[conversation.status]}>{statusLabels[conversation.status]}</Pill>
                        <span className="flex w-28 items-center gap-1.5 truncate text-ink-muted max-lg:hidden">
                            {conversation.assignee ? (
                                <>
                                    <span className="grid size-6 place-items-center rounded-full bg-(--section-overview) text-[10px] font-bold text-ink">
                                        {initials(conversation.assignee.name)}
                                    </span>
                                    <span className="truncate text-ink">
                                        {conversation.assignee.name.split(' ')[0]}
                                    </span>
                                </>
                            ) : (
                                <>
                                    <span className="size-6 rounded-full border border-dashed border-field" />
                                    Unassigned
                                </>
                            )}
                        </span>
                    </>
                )}
                <span className={`w-16 text-right ${conversation.unread ? 'font-bold text-ink' : 'text-ink-muted'}`}>
                    {when(conversation.last_message_at)}
                </span>
            </span>
        </Link>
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
