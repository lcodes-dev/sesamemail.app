import { router, usePage } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import Icon from '@/components/ui/Icon';
import { Kbd } from '@/components/ui/primitives';
import LoadMore from '@/components/ui/LoadMore';
import PageHeader from '@/components/ui/PageHeader';
import BulkBar from '@/components/inboxes/BulkBar';
import { ListHeader, NothingHere, Row } from '@/components/inboxes/ConversationList';
import { ReadOnlyNotice, useInboxReadOnly } from '@/components/inboxes/ReadOnly';
import ConversationPane, { type Member, type Pane, isShortcut } from '@/components/inboxes/ConversationPane';
import ComposeDrawer from '@/components/inboxes/ComposeDrawer';
import CreateInboxDrawer, { type DomainChoice } from '@/components/inboxes/CreateInboxDrawer';
import CustomerPanel from '@/components/inboxes/CustomerPanel';
import { Empty, UpNext } from '@/components/inboxes/EmptyStates';
import { type InboxRow, type CountedView, type InboxView, paneProps } from '@/components/inboxes/InboxSelector';
import AppLayout from '@/layouts/AppLayout';
import { number } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import type { Conversation } from '@/types';

interface Props {
    conversations: { data: Conversation[] };
    view: InboxView;
    inboxes: InboxRow[];
    counts: Record<CountedView, number>;
    members: Member[];
    saved_replies: { id: string; name: string; body: string }[];
    refused_types: string[];
    open: Pane | null;
    domains: DomainChoice[];
    held_emails: number;
    update_permissions_url: string | null;
}

const emptySet = new Set<string>();

export default function Index(props: Props) {
    const { inboxes, domains, update_permissions_url, saved_replies, refused_types } = props;
    const canManage = !useInboxReadOnly();
    const query = useQuery();
    const [creating, setCreating] = useState(canManage && query.get('add') !== null);
    const [composing, setComposing] = useState(false);
    const create = () => canManage && setCreating(true);
    const compose = () => canManage && setComposing(true);
    const drawer = creating && canManage && (
        <CreateInboxDrawer domains={domains} updateUrl={update_permissions_url} onClose={() => setCreating(false)} />
    );
    const composeDrawer = composing && canManage && (
        <ComposeDrawer
            inboxes={inboxes}
            defaultInboxId={query.get('inbox') ?? undefined}
            savedReplies={saved_replies}
            refusedTypes={refused_types}
            onClose={() => setComposing(false)}
        />
    );

    if (inboxes.length === 0) {
        return (
            <AppLayout title="Inbox">
                <PageHeader title="Inbox" description="Email people send you, in one place" />
                <Empty domains={domains} updateUrl={update_permissions_url} onCreate={create} />
                {drawer}
            </AppLayout>
        );
    }

    return (
        <AppLayout title={props.open ? props.open.conversation.subject : 'Inbox'} bleed>
            <Workspace {...props} onCreate={create} onCompose={compose} />
            {drawer}
            {composeDrawer}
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
    held_emails,
    onCreate,
    onCompose,
}: Props & { onCreate: () => void; onCompose: () => void }) {
    const { base } = useWorkspace();
    const me = usePage().props.user?.id ?? '';
    const query = useQuery();
    const inbox = inboxes.find((row) => row.id === query.get('inbox'));
    const scope = `${view}:${inbox?.id ?? ''}`;
    const [customerOpen, setCustomerOpen] = useState(false);
    const [selection, setSelection] = useState<{ scope: string; ids: Set<string> }>({ scope, ids: emptySet });
    const [searching, setSearching] = useState(query.get('q') !== null);
    const [opened, setOpened] = useState<Set<string>>(new Set());
    const readOnly = useInboxReadOnly();
    const selected = !readOnly && selection.scope === scope ? selection.ids : emptySet;
    const rows = conversations.data;
    const at = rows.findIndex((row) => row.id === open?.conversation.id);

    const setSelected = (ids: Set<string>) => setSelection({ scope, ids });
    const clearSelected = () => setSelection({ scope, ids: emptySet });

    const toggle = (id: string) => {
        if (readOnly) {
            return;
        }
        const next = new Set(selected);
        if (!next.delete(id)) {
            next.add(id);
        }
        setSelected(next);
    };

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
    const filter = (changes: Record<string, string | null>) => {
        clearSelected();
        router.get(href({ ...changes, conversation: null }), {}, { preserveState: true, replace: true });
    };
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

    const onKey = useEffectEvent((event: KeyboardEvent) => {
        if (!isShortcut(event)) {
            return;
        }
        if (event.key === 'Escape' && selected.size > 0) {
            clearSelected();
        } else if (event.key === '/') {
            event.preventDefault();
            setSearching(true);
        } else if (event.key === 'c' && !readOnly) {
            event.preventDefault();
            onCompose();
        } else if (event.key === 'x' && open && !readOnly) {
            toggle(open.conversation.id);
        } else if ((event.key === 'j' || event.key === 'Enter') && !open) {
            event.preventDefault();
            show(rows[0]);
        }
    });

    useEffect(() => {
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, []);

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
                    canManage={!readOnly}
                    searching={searching}
                    onSearch={setSearching}
                    onCompose={onCompose}
                    onCreate={onCreate}
                    filter={filter}
                    href={href}
                />
                {readOnly && <ReadOnlyNotice compact held={held_emails} />}

                <div className="min-h-0 flex-1 overflow-auto">
                    <LoadMore data="conversations" size="sm" bordered={false}>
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
                                onToggle={readOnly ? undefined : () => toggle(conversation.id)}
                                onOpen={() => setOpened((ids) => new Set(ids).add(conversation.id))}
                                href={href({ conversation: conversation.id })}
                            />
                        ))}
                    </LoadMore>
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

                {!readOnly && selected.size > 0 ? (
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
                        onClear={clearSelected}
                    />
                ) : (
                    <footer className="flex items-center gap-1.5 border-t border-line px-3.5 py-2 text-xs text-ink-muted">
                        <Kbd>j</Kbd>
                        <Kbd>k</Kbd> move <span className="w-1.5" />
                        <Kbd>↵</Kbd> open
                        {!readOnly && (
                            <>
                                <span className="w-1.5" />
                                <Kbd>x</Kbd> select
                            </>
                        )}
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
                    <div className="grid h-full place-items-center text-center text-ui text-ink-muted">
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
