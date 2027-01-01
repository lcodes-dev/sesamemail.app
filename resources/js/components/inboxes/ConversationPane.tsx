import { router } from '@inertiajs/react';
import { useEffect, useEffectEvent, useRef, useState } from 'react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import Menu from '@/components/ui/Menu';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import { Avatar, Kbd } from '@/components/ui/primitives';
import BlockSenderDialog from '@/components/inboxes/BlockSenderDialog';
import PriorityBars from '@/components/inboxes/PriorityBars';
import MessageCard, { type Delivery, deliveryLabels } from '@/components/inboxes/MessageCard';
import { ReadOnlyNotice, useInboxReadOnly } from '@/components/inboxes/ReadOnly';
import ReplyComposer, { type ComposerHandle } from '@/components/inboxes/ReplyComposer';
import { checked, day, when } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { Conversation, ConversationMessage, ConversationStatus, InboxKind, Priority } from '@/types';

export interface Pane {
    conversation: Conversation;
    inbox: { id: string; name: string; kind: InboxKind; address: string; signature: string | null };
    messages: ConversationMessage[];
    deliveries: Record<string, Delivery>;
    contact: { id: string; email: string; name: string | null; status: string; since: string; lists: string[] } | null;
    sent: { ses_message_id: string; subject: string | null; sent_at: string; events: string[] }[];
    previous: Conversation[];
    saved_replies: { id: string; name: string; body: string }[];
    draft: { body: string; author_name: string; source: string; updated_at: string } | null;
    refused_types: string[];
}

export interface Member {
    id: string;
    name: string;
}

const statuses: { status: ConversationStatus; label: string }[] = [
    { status: 'open', label: 'Open' },
    { status: 'waiting', label: 'Waiting' },
    { status: 'closed', label: 'Closed' },
];
const priorities: Priority[] = ['urgent', 'high', 'medium', 'low', 'none'];

export const priorityLabel = (priority: Priority) =>
    priority === 'none' ? 'No priority' : priority.charAt(0).toUpperCase() + priority.slice(1);

export const conversationHref = (base: string, conversation: Pick<Conversation, 'id' | 'inbox_id'>) =>
    `${base}/inboxes?${new URLSearchParams({ inbox: conversation.inbox_id, conversation: conversation.id })}`;

/** Whether a key press is meant for the page rather than a field being typed in. */
export function isShortcut(event: KeyboardEvent) {
    const target = event.target as HTMLElement;

    return (
        !event.metaKey &&
        !event.ctrlKey &&
        !event.altKey &&
        !target.closest('input, textarea, select, [contenteditable]')
    );
}

export function IconButton({
    label,
    icon,
    onClick,
}: {
    label: string;
    icon: 'chevron-up' | 'chevron-down' | 'close';
    onClick?: () => void;
}) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            onClick={onClick}
            disabled={!onClick}
            className="grid size-7 cursor-pointer place-items-center rounded-lg border border-line bg-surface text-ink disabled:cursor-default disabled:opacity-40"
        >
            <Icon name={icon} className="size-3.5" />
        </button>
    );
}

export default function ConversationPane({
    pane,
    members,
    me,
    customerOpen,
    onToggleCustomer,
    onStep,
}: {
    pane: Pane;
    members: Member[];
    me: string;
    customerOpen: boolean;
    onToggleCustomer: () => void;
    onStep?: { previous?: () => void; next?: () => void };
}) {
    const { conversation, inbox, messages, deliveries } = pane;
    const { base } = useWorkspace();
    const path = `${base}/conversations/${conversation.id}`;
    const composer = useRef<ComposerHandle>(null);
    const readOnly = useInboxReadOnly();
    const [expanded, setExpanded] = useState(false);
    const [blocking, setBlocking] = useState(false);
    const support = inbox.kind === 'support';
    const customer = conversation.customer_name ?? conversation.customer_email;
    const change = (data: Record<string, string | boolean>) =>
        router.put(path, data, { preserveScroll: true, preserveState: true });
    const sending = Object.values(deliveries).some((delivery) => delivery.status === 'sending');
    const hidden = messages.length > 3 && !expanded ? messages.length - 2 : 0;
    const lastHidden = hidden > 0 ? messages[hidden - 1] : undefined;

    usePollWhile(true, 10000, ['open', 'counts']);
    usePollWhile(sending, 3000, ['open']);

    const onKey = useEffectEvent((event: KeyboardEvent) => {
        if (!isShortcut(event)) {
            return;
        }
        const handled: Record<string, () => void> = {
            k: () => onStep?.previous?.(),
            j: () => onStep?.next?.(),
            ...(readOnly
                ? {}
                : {
                      e: () =>
                          conversation.status !== 'spam' &&
                          change({ status: conversation.status === 'closed' ? 'open' : 'closed' }),
                      u: () => router.put(path, { unread: true }),
                      r: () => composer.current?.focus('reply'),
                      n: () => composer.current?.focus('note'),
                  }),
        };
        if (handled[event.key]) {
            event.preventDefault();
            handled[event.key]();
        }
    });

    useEffect(() => {
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, []);

    return (
        <div className="flex h-full min-w-0 flex-col">
            <header className="flex flex-col gap-2.5 border-b border-line px-6 pt-3.5 pb-3.5">
                <div className="flex items-center gap-1.5 text-xs text-ink-muted">
                    <span className="mr-auto truncate">
                        {support ? <span className="font-mono">#{conversation.number}</span> : inbox.name}
                        {' · '}
                        {support ? `Started ${day(conversation.created_at)}` : checked(conversation.last_message_at)}
                    </span>
                    {onStep && (
                        <>
                            <Kbd>k</Kbd>
                            <IconButton label="Previous conversation" onClick={onStep.previous} icon="chevron-up" />
                            <IconButton label="Next conversation" onClick={onStep.next} icon="chevron-down" />
                            <Kbd>j</Kbd>
                        </>
                    )}
                    <button
                        type="button"
                        onClick={onToggleCustomer}
                        aria-pressed={customerOpen}
                        aria-label={support ? 'Customer details' : 'Sender details'}
                        title={support ? 'Customer details' : 'Sender details'}
                        className={`ml-1 grid size-7 cursor-pointer place-items-center rounded-full border border-line ${customerOpen ? 'bg-primary text-primary-ink' : 'bg-surface text-ink'}`}
                    >
                        <Icon name="person" className="size-4" />
                    </button>
                </div>
                <h1 className="m-0 font-display text-xl leading-tight font-extrabold tracking-tight">
                    {conversation.subject}
                </h1>
                <p className="m-0 -mt-1.5 text-ui text-ink-muted">
                    <b className="text-ink">{customer}</b> {conversation.customer_name && conversation.customer_email}
                    {' · '}
                    {pane.previous.length > 0
                        ? `${pane.previous.length} earlier conversation${pane.previous.length === 1 ? '' : 's'}`
                        : 'first conversation'}
                </p>
                {!readOnly && conversation.status !== 'spam' && (
                    <div className="flex flex-wrap items-center gap-2">
                        {support ? (
                            <>
                                <span className="flex h-8 items-center rounded-control border border-line bg-surface p-0.5">
                                    {statuses.map(({ status, label }) => (
                                        <button
                                            key={status}
                                            type="button"
                                            onClick={() => change({ status })}
                                            className={`flex h-full cursor-pointer items-center gap-1.5 rounded-lg border-0 px-2.5 text-ui font-semibold ${
                                                conversation.status === status
                                                    ? 'bg-primary/15 text-ink'
                                                    : 'bg-transparent text-ink-muted hover:text-ink'
                                            }`}
                                        >
                                            {conversation.status === status && (
                                                <span className="seed h-[7px] w-[5px] bg-primary" />
                                            )}
                                            {label}
                                            {status === 'closed' && <Kbd>e</Kbd>}
                                        </button>
                                    ))}
                                </span>
                                <SelectButton
                                    label="Priority"
                                    value={conversation.priority}
                                    onChange={(priority) => change({ priority })}
                                    options={priorities.map((priority) => ({
                                        value: priority,
                                        label: priorityLabel(priority),
                                    }))}
                                >
                                    <PriorityBars priority={conversation.priority} />
                                    {priorityLabel(conversation.priority)}
                                </SelectButton>
                                <SelectButton
                                    label="Assignee"
                                    value={conversation.assignee_id ?? ''}
                                    onChange={(id) => change(id ? { assignee_id: id } : { unassign: true })}
                                    options={[
                                        { value: '', label: 'Unassigned' },
                                        ...members.map((member) => ({
                                            value: member.id,
                                            label: member.id === me ? `${member.name} (me)` : member.name,
                                        })),
                                    ]}
                                >
                                    <Avatar
                                        name={conversation.assignee?.name ?? '?'}
                                        size="size-5 text-[9px]"
                                        empty={!conversation.assignee}
                                    />
                                    {conversation.assignee_id === me
                                        ? 'Me'
                                        : (conversation.assignee?.name.split(' ')[0] ?? 'Unassigned')}
                                </SelectButton>
                                <span className="ml-auto">
                                    <Menu
                                        label="More"
                                        items={[
                                            {
                                                label: 'Mark unread',
                                                onSelect: () => router.put(path, { unread: true }),
                                            },
                                            { label: 'Spam', onSelect: () => change({ status: 'spam' }), danger: true },
                                            { label: 'Block sender…', onSelect: () => setBlocking(true) },
                                        ]}
                                    />
                                </span>
                            </>
                        ) : (
                            <>
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    onClick={() =>
                                        change({ status: conversation.status === 'closed' ? 'open' : 'closed' })
                                    }
                                >
                                    <Icon name="archive" className="size-4" />
                                    {conversation.status === 'closed' ? 'Move to inbox' : 'Archive'}
                                    <Kbd>e</Kbd>
                                </Button>
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    onClick={() => router.put(path, { unread: true })}
                                >
                                    <Icon name="mail" className="size-4" />
                                    Mark unread
                                    <Kbd>u</Kbd>
                                </Button>
                                <Button variant="secondary" size="sm" onClick={() => change({ status: 'spam' })}>
                                    <Icon name="spam" className="size-4" />
                                    Spam
                                </Button>
                                <span className="ml-auto">
                                    <Menu
                                        label="More"
                                        items={[{ label: 'Block sender…', onSelect: () => setBlocking(true) }]}
                                    />
                                </span>
                            </>
                        )}
                    </div>
                )}
            </header>

            {conversation.status === 'spam' && (
                <div className="border-b border-line bg-page px-6 py-3">
                    <Notice
                        tone="neutral"
                        icon="spam"
                        action={
                            !readOnly && (
                                <Button
                                    variant="secondary"
                                    size="sm"
                                    onClick={() => change({ status: 'open', allow_sender: true })}
                                >
                                    Not spam
                                </Button>
                            )
                        }
                    >
                        This conversation is in Spam. Not spam moves it to your inbox and allows{' '}
                        <b className="font-semibold text-ink">{conversation.customer_email}</b>.
                    </Notice>
                </div>
            )}

            <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-auto bg-page px-6 py-4">
                {lastHidden && (
                    <button
                        type="button"
                        onClick={() => setExpanded(true)}
                        className="flex min-h-10 cursor-pointer items-center gap-2 rounded-card border border-dashed border-field bg-transparent px-3.5 text-left text-ui text-ink"
                    >
                        <Icon name="expand" className="size-4 text-ink-muted" />
                        <b>{hidden} earlier messages</b>
                        <span className="ml-auto flex items-center gap-2 text-xs text-ink-muted">
                            {deliveries[lastHidden.id] && (
                                <Pill tone={deliveryLabels[deliveries[lastHidden.id].status].tone}>
                                    {deliveryLabels[deliveries[lastHidden.id].status].label}
                                </Pill>
                            )}
                            {when(lastHidden.created_at)}
                        </span>
                    </button>
                )}
                {messages.slice(hidden).map((message) => (
                    <MessageCard
                        key={message.id}
                        message={message}
                        delivery={deliveries[message.id]}
                        customer={customer}
                        path={path}
                    />
                ))}
            </div>

            {readOnly ? (
                <div className="bg-page px-6 pb-4 lg:hidden">
                    <ReadOnlyNotice />
                </div>
            ) : (
                <div className="bg-page px-6 pb-4">
                    <ReplyComposer ref={composer} pane={pane} members={members} path={path} />
                </div>
            )}
            {blocking && (
                <BlockSenderDialog
                    conversationId={conversation.id}
                    email={conversation.customer_email}
                    onClose={() => setBlocking(false)}
                />
            )}
        </div>
    );
}

/** A native select dressed as a button, so it stays keyboard and screen reader friendly. */
function SelectButton({
    label,
    value,
    options,
    onChange,
    children,
}: {
    label: string;
    value: string;
    options: { value: string; label: string }[];
    onChange: (value: string) => void;
    children: React.ReactNode;
}) {
    return (
        <label className="relative flex h-8 cursor-pointer items-center gap-1.5 rounded-control border border-line bg-surface pr-2 pl-2.5 text-ui font-semibold shadow-card">
            {children}
            <Icon name="chevron-down" className="size-3.5 text-ink-muted" />
            <select
                aria-label={label}
                value={value}
                onChange={(event) => onChange(event.target.value)}
                className="absolute inset-0 cursor-pointer opacity-0"
            >
                {options.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
        </label>
    );
}
