import { Link, router, useForm } from '@inertiajs/react';
import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react';

import Button from '@/components/Button';
import Icon from '@/components/Icon';
import Menu from '@/components/Menu';
import Pill from '@/components/Pill';
import PriorityBars from '@/components/PriorityBars';
import { initials } from '@/components/Shell';
import { useToast } from '@/components/Toast';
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
}

export interface Member {
    id: string;
    name: string;
}

interface Delivery {
    status: 'sending' | 'sent' | 'delivered' | 'failed';
    detail: string | null;
}

const deliveryLabels = {
    sending: { label: 'Sending', tone: 'neutral' },
    sent: { label: 'Sent', tone: 'neutral' },
    delivered: { label: 'Delivered', tone: 'ok' },
    failed: { label: 'Failed', tone: 'bad' },
} as const;

const statuses: { status: ConversationStatus; label: string }[] = [
    { status: 'open', label: 'Open' },
    { status: 'waiting', label: 'Waiting' },
    { status: 'closed', label: 'Closed' },
];
const priorities: Priority[] = ['urgent', 'high', 'medium', 'low', 'none'];
const shown = ['delivery', 'open', 'click', 'bounce', 'complaint'];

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
    const [expanded, setExpanded] = useState(false);
    const support = inbox.kind === 'support';
    const customer = conversation.customer_name ?? conversation.customer_email;
    const change = (data: Record<string, string | boolean>) =>
        router.put(path, data, { preserveScroll: true, preserveState: true });
    const sending = Object.values(deliveries).some((delivery) => delivery.status === 'sending');
    const hidden = messages.length > 3 && !expanded ? messages.length - 2 : 0;
    const lastHidden = hidden > 0 ? messages[hidden - 1] : undefined;

    usePollWhile(true, 10000, ['open', 'counts']);
    usePollWhile(sending, 3000, ['open']);

    useEffect(() => setExpanded(false), [conversation.id]);

    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if (!isShortcut(event)) {
                return;
            }
            const handled: Record<string, () => void> = {
                e: () =>
                    conversation.status !== 'spam' &&
                    change({ status: conversation.status === 'closed' ? 'open' : 'closed' }),
                u: () => router.put(path, { unread: true }),
                r: () => composer.current?.focus('reply'),
                n: () => composer.current?.focus('note'),
                k: () => onStep?.previous?.(),
                j: () => onStep?.next?.(),
            };
            if (handled[event.key]) {
                event.preventDefault();
                handled[event.key]();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    });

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
                <p className="m-0 -mt-1.5 text-[13px] text-ink-muted">
                    <b className="text-ink">{customer}</b> {conversation.customer_name && conversation.customer_email}
                    {' · '}
                    {pane.previous.length > 0
                        ? `${pane.previous.length} earlier conversation${pane.previous.length === 1 ? '' : 's'}`
                        : 'first conversation'}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                    {conversation.status === 'spam' ? (
                        <Button variant="secondary" size="sm" onClick={() => change({ status: 'open' })}>
                            Not spam
                        </Button>
                    ) : support ? (
                        <>
                            <span className="flex h-8 items-center rounded-control border border-line bg-surface p-0.5">
                                {statuses.map(({ status, label }) => (
                                    <button
                                        key={status}
                                        type="button"
                                        onClick={() => change({ status })}
                                        className={`flex h-full cursor-pointer items-center gap-1.5 rounded-lg border-0 px-2.5 text-[13px] font-semibold ${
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
                                        { label: 'Mark unread', onSelect: () => router.put(path, { unread: true }) },
                                        { label: 'Spam', onSelect: () => change({ status: 'spam' }), danger: true },
                                    ]}
                                />
                            </span>
                        </>
                    ) : (
                        <>
                            <Button
                                variant="secondary"
                                size="sm"
                                onClick={() => change({ status: conversation.status === 'closed' ? 'open' : 'closed' })}
                            >
                                <Icon name="archive" className="size-4" />
                                {conversation.status === 'closed' ? 'Move to inbox' : 'Archive'}
                                <Kbd>e</Kbd>
                            </Button>
                            <Button variant="secondary" size="sm" onClick={() => router.put(path, { unread: true })}>
                                <Icon name="mail" className="size-4" />
                                Mark unread
                                <Kbd>u</Kbd>
                            </Button>
                            <Button variant="secondary" size="sm" onClick={() => change({ status: 'spam' })}>
                                <Icon name="spam" className="size-4" />
                                Spam
                            </Button>
                        </>
                    )}
                </div>
            </header>

            <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-auto bg-page px-6 py-4">
                {lastHidden && (
                    <button
                        type="button"
                        onClick={() => setExpanded(true)}
                        className="flex min-h-10 cursor-pointer items-center gap-2 rounded-card border border-dashed border-field bg-transparent px-3.5 text-left text-[13px] text-ink"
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
                    <Message
                        key={message.id}
                        message={message}
                        delivery={deliveries[message.id]}
                        customer={customer}
                        path={path}
                    />
                ))}
            </div>

            <div className="bg-page px-6 pb-4">
                <Composer ref={composer} pane={pane} members={members} path={path} />
            </div>
        </div>
    );
}

export function CustomerPanel({ pane, onClose }: { pane: Pane; onClose: () => void }) {
    const { conversation, contact, sent, previous, messages, deliveries } = pane;
    const { base } = useWorkspace();
    const toast = useToast();
    const support = pane.inbox.kind === 'support';
    const name = conversation.customer_name ?? conversation.customer_email;
    const first = name.split(' ')[0];
    const fromThem = messages.filter((message) => message.kind === 'inbound').length;
    const ours = messages.filter((message) => message.kind === 'outbound');
    const lastReply = ours.length > 0 ? deliveries[ours[ours.length - 1].id] : undefined;
    const row = 'grid grid-cols-[84px_minmax(0,1fr)] items-center gap-x-3 gap-y-2.5 text-[13px]';

    return (
        <aside className="flex h-full flex-col overflow-auto border-l border-line bg-surface">
            <div className="flex items-center justify-between px-4 pt-3.5 pb-2 text-xs font-semibold text-ink-muted">
                {support ? 'Customer' : 'Sender'}
                <IconButton label="Close details" onClick={onClose} icon="close" />
            </div>
            <div className="flex flex-col gap-3 border-b border-line px-4 pb-4">
                <div className="flex items-center gap-3">
                    <Avatar name={name} size="size-11 text-sm" />
                    <div className="min-w-0">
                        <div className="truncate font-bold">{name}</div>
                        <div className="truncate text-xs text-ink-muted">{conversation.customer_email}</div>
                    </div>
                </div>
                <Button
                    variant="secondary"
                    size="sm"
                    onClick={async () => {
                        await navigator.clipboard.writeText(conversation.customer_email);
                        toast('Email copied.');
                    }}
                >
                    <Icon name="copy" className="size-3.5" />
                    Copy email
                </Button>
            </div>

            <dl className={`${row} m-0 border-b border-line p-4`}>
                <dt className="text-ink-muted">Contact</dt>
                <dd className="m-0">
                    {contact ? (
                        <Pill status={contact.status}>{contact.status}</Pill>
                    ) : (
                        <Pill tone="neutral">Not in Audience</Pill>
                    )}
                </dd>
                {contact && (
                    <>
                        <dt className="text-ink-muted">Since</dt>
                        <dd className="m-0">{day(contact.since)}</dd>
                        <dt className="text-ink-muted">Lists</dt>
                        <dd className="m-0 flex flex-wrap gap-1">
                            {contact.lists.length === 0
                                ? '—'
                                : contact.lists.map((list) => (
                                      <span key={list} className="rounded bg-fill px-1.5 text-xs font-semibold">
                                          {list}
                                      </span>
                                  ))}
                        </dd>
                    </>
                )}
            </dl>

            <div className="border-b border-line p-4">
                <h3 className="m-0 mb-2.5 text-xs font-semibold text-ink-muted">In this conversation</h3>
                <dl className={`${row} m-0`}>
                    <dt className="text-ink-muted">Messages</dt>
                    <dd className="m-0">
                        {messages.filter((message) => message.kind !== 'note').length} · {fromThem} from {first}
                    </dd>
                    {lastReply && (
                        <>
                            <dt className="text-ink-muted">Your reply</dt>
                            <dd className="m-0">
                                <Pill tone={deliveryLabels[lastReply.status].tone}>
                                    {deliveryLabels[lastReply.status].label}
                                </Pill>
                            </dd>
                        </>
                    )}
                </dl>
            </div>

            {sent.length > 0 && (
                <div className="border-b border-line p-4">
                    <h3 className="m-0 mb-2 text-xs font-semibold text-ink-muted">Emails we sent</h3>
                    {sent.map((email) => (
                        <div key={email.ses_message_id} className="flex items-center gap-2 py-1.5">
                            <div className="mr-auto min-w-0">
                                <div className="truncate text-[13px] font-semibold">{email.subject ?? 'Email'}</div>
                                <div className="text-xs text-ink-muted">{day(email.sent_at)}</div>
                            </div>
                            {email.events
                                .filter((event) => shown.includes(event))
                                .slice(-1)
                                .map((event) => (
                                    <Pill key={event} status={event === 'bounce' ? 'bounced' : event}>
                                        {eventLabel(event)}
                                    </Pill>
                                ))}
                        </div>
                    ))}
                </div>
            )}

            <div className="p-4">
                <h3 className="m-0 mb-2 flex text-xs font-semibold text-ink-muted">
                    Earlier conversations <span className="ml-auto">{previous.length}</span>
                </h3>
                {previous.length === 0 ? (
                    <p className="m-0 text-[13px] text-ink-muted">
                        This is the first time {first} has written to {pane.inbox.name}.
                    </p>
                ) : (
                    previous.map((earlier) => (
                        <Link
                            key={earlier.id}
                            href={conversationHref(base, earlier)}
                            preserveState
                            className="flex items-center gap-2.5 rounded-lg py-1.5 text-ink no-underline hover:no-underline"
                        >
                            <span className="w-7 font-mono text-xs text-ink-muted">#{earlier.number}</span>
                            <span className="mr-auto min-w-0">
                                <span className="block truncate text-[13px] font-semibold">{earlier.subject}</span>
                                <span className="text-xs text-ink-muted">{day(earlier.last_message_at)}</span>
                            </span>
                            <Pill tone="neutral">{earlier.status}</Pill>
                        </Link>
                    ))
                )}
            </div>
        </aside>
    );
}

function eventLabel(event: string) {
    return { delivery: 'Delivered', open: 'Opened', click: 'Clicked', bounce: 'Bounced', complaint: 'Complained' }[
        event
    ];
}

export function Avatar({
    name,
    size = 'size-9 text-xs',
    tone = 'bg-fill',
    empty = false,
}: {
    name: string;
    size?: string;
    tone?: string;
    empty?: boolean;
}) {
    if (empty) {
        return <span className={`shrink-0 rounded-full border border-dashed border-field ${size}`} />;
    }

    return (
        <span
            className={`grid shrink-0 place-items-center rounded-full font-bold ${tone === 'bg-fill' ? 'text-ink' : 'text-bubble-ink'} ${size} ${tone}`}
        >
            {initials(name)}
        </span>
    );
}

export function Kbd({ children }: { children: React.ReactNode }) {
    return (
        <kbd className="inline-grid h-[18px] min-w-[18px] place-items-center rounded border border-line bg-surface px-1 font-mono text-[10.5px] leading-none font-medium text-ink-muted">
            {children}
        </kbd>
    );
}

function IconButton({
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
        <label className="relative flex h-8 cursor-pointer items-center gap-1.5 rounded-control border border-line bg-surface pr-2 pl-2.5 text-[13px] font-semibold shadow-card">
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

function Message({
    message,
    delivery,
    customer,
    path,
}: {
    message: ConversationMessage;
    delivery?: Delivery;
    customer: string;
    path: string;
}) {
    const [images, setImages] = useState(false);
    const note = message.kind === 'note';
    const ours = message.kind === 'outbound';
    const name = message.author_label ?? message.from_name ?? message.from_email;
    const hasImages = message.html !== null && /<img\b/i.test(message.html);
    const passed = message.kind === 'inbound' && !message.verdicts.spam && !message.verdicts.virus;
    const body =
        message.html && images ? (
            // Sanitised on receipt; images stay off until asked so trackers don't fire on open.
            <div className="prose-email" dangerouslySetInnerHTML={{ __html: message.html }} />
        ) : (
            <div className="whitespace-pre-wrap">{message.text}</div>
        );

    return (
        <article
            className={`rounded-card border px-4 py-3.5 shadow-card ${note ? 'border-primary/40 bg-primary/10' : 'border-line bg-surface'}`}
        >
            <header className="mb-1.5 flex items-center gap-2.5">
                <Avatar name={name} size="size-8 text-[11px]" tone={ours || note ? 'bg-primary/40' : 'bg-fill'} />
                <div className="mr-auto flex min-w-0 items-center gap-1.5 text-[13px]">
                    <b className="shrink-0 text-sm">{name}</b>
                    {note ? (
                        <span className="rounded-full bg-primary/30 px-2 text-xs font-semibold">Internal note</span>
                    ) : (
                        <span className="truncate text-ink-muted">{ours ? `to ${customer}` : message.from_email}</span>
                    )}
                </div>
                {passed && (
                    <span
                        title="Spam and virus checks passed"
                        className="flex shrink-0 items-center gap-1 text-xs font-semibold whitespace-nowrap text-ok max-sm:hidden"
                    >
                        <Icon name="shield" className="size-3.5" />
                        Checks passed
                    </span>
                )}
                {delivery && (
                    <Pill tone={deliveryLabels[delivery.status].tone}>{deliveryLabels[delivery.status].label}</Pill>
                )}
                <time className="text-xs whitespace-nowrap text-ink-muted">{when(message.created_at)}</time>
            </header>

            <div className="flex flex-col gap-3 pl-[42px] text-sm leading-relaxed">
                {delivery?.status === 'failed' && (
                    <div className="flex items-center gap-3 rounded-lg bg-bad-bg px-3 py-2 text-[13px] text-bad">
                        <span className="mr-auto">Not delivered{delivery.detail ? `: ${delivery.detail}` : '.'}</span>
                        <Button
                            variant="secondary"
                            size="sm"
                            onClick={() =>
                                router.post(`${path}/retries`, { message_id: message.id }, { preserveScroll: true })
                            }
                        >
                            Retry
                        </Button>
                    </div>
                )}
                {message.kind === 'inbound' && message.verdicts.dmarc && (
                    <div className="rounded-lg bg-warn-bg px-3 py-2 text-[13px] text-warn">
                        ⚠ Failed DMARC. This sender may be spoofed, so check before acting on anything it asks.
                    </div>
                )}
                {hasImages && !images && (
                    <div className="rounded-lg bg-fill px-3 py-2 text-[13px] text-ink-muted">
                        Images are hidden ·{' '}
                        <button
                            type="button"
                            onClick={() => setImages(true)}
                            className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                        >
                            Show images
                        </button>
                    </div>
                )}
                {body}
                {message.attachments.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                        {message.attachments.map((attachment, index) => (
                            <a
                                key={index}
                                href={`${path}/attachment?message=${message.id}&index=${index}`}
                                className="flex items-center gap-2 rounded-lg border border-line px-3 py-2 text-[13px] text-ink"
                            >
                                <b>{attachment.filename}</b>
                                <span className="text-ink-muted">· {Math.ceil(attachment.size / 1024)} KB</span>
                            </a>
                        ))}
                    </div>
                )}
            </div>
        </article>
    );
}

interface ComposerHandle {
    focus: (mode: 'reply' | 'note') => void;
}

const Composer = forwardRef<ComposerHandle, { pane: Pane; members: Member[]; path: string }>(function Composer(
    { pane, members, path },
    ref,
) {
    const { conversation, inbox, saved_replies } = pane;
    const [mode, setMode] = useState<'reply' | 'note'>('reply');
    const field = useRef<HTMLTextAreaElement>(null);
    const form = useForm({ body: '', close: false });
    const support = inbox.kind === 'support';
    const customer = conversation.customer_name ?? conversation.customer_email;
    const slash = mode === 'reply' && form.data.body.startsWith('/');
    const query = form.data.body.slice(1).toLowerCase();
    const matches = slash ? saved_replies.filter((reply) => reply.name.toLowerCase().includes(query)) : [];
    const mention = mode === 'note' ? /@(\w*)$/.exec(form.data.body) : null;
    const people = mention
        ? members.filter((member) => member.name.toLowerCase().startsWith(mention[1].toLowerCase()))
        : [];

    useImperativeHandle(ref, () => ({
        focus: (next) => {
            setMode(next);
            field.current?.focus();
        },
    }));

    useEffect(() => form.reset(), [conversation.id]); // eslint-disable-line react-hooks/exhaustive-deps

    const fill = (reply: { body: string }) =>
        form.setData(
            'body',
            reply.body
                .replaceAll('{{contact.name}}', conversation.customer_name ?? '')
                .replaceAll('{{conversation.number}}', String(conversation.number)),
        );
    const send = (close = false) => {
        if (form.data.body.trim() === '') {
            return;
        }
        form.transform((data) => (mode === 'reply' ? { ...data, close } : { body: data.body }));
        form.post(`${path}/${mode === 'reply' ? 'replies' : 'notes'}`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => form.reset(),
        });
    };
    const tab = (value: 'reply' | 'note', text: string, key: string) => (
        <button
            type="button"
            onClick={() => setMode(value)}
            className={`flex cursor-pointer items-center gap-1.5 border-0 border-b-2 bg-transparent px-2 py-2 text-[13px] font-semibold ${
                mode === value ? 'border-ink text-ink' : 'border-transparent text-ink-muted'
            }`}
        >
            <Icon name={value === 'reply' ? 'reply' : 'lock'} className="size-3.5" />
            {text}
            <Kbd>{key}</Kbd>
        </button>
    );

    if (conversation.status === 'spam') {
        return (
            <p className="m-0 rounded-card border border-line bg-surface px-4 py-3 text-[13px] text-ink-muted">
                This is in Spam, so replying is off. Mark it as not spam to answer.
            </p>
        );
    }

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault();
                send();
            }}
            className={`relative rounded-card border shadow-card ${mode === 'note' ? 'border-primary/40 bg-primary/10' : 'border-line bg-surface'}`}
        >
            <div className="flex items-center gap-2 border-b border-line px-2">
                {tab('reply', 'Reply', 'r')}
                {tab('note', 'Internal note', 'n')}
                {mode === 'reply' && (
                    <span className="ml-auto truncate pr-2 text-xs text-ink-muted">
                        To <b className="text-ink">{customer}</b>
                    </span>
                )}
            </div>
            <textarea
                ref={field}
                value={form.data.body}
                onChange={(event) => form.setData('body', event.target.value)}
                onKeyDown={(event) => {
                    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
                        send();
                    } else if (event.key === 'Escape') {
                        field.current?.blur();
                    }
                }}
                placeholder={
                    mode === 'reply'
                        ? `Reply to ${customer.split(' ')[0]}…`
                        : 'Write a note for your team. Type @ to mention someone.'
                }
                rows={3}
                className="block w-full resize-y border-0 bg-transparent px-3 py-2.5 text-sm outline-none"
            />
            {mode === 'reply' && inbox.signature && form.data.body !== '' && (
                <div className="px-3 pb-2 text-[13px] whitespace-pre-wrap text-ink-muted">{inbox.signature}</div>
            )}
            {(matches.length > 0 || people.length > 0) && (
                <div className="absolute bottom-14 left-3 z-10 flex min-w-56 flex-col rounded-[10px] border border-line bg-surface p-1 shadow-float">
                    {matches.map((reply) => (
                        <button key={reply.id} type="button" onClick={() => fill(reply)} className={suggestion}>
                            {reply.name}
                        </button>
                    ))}
                    {mention &&
                        people.map((member) => (
                            <button
                                key={member.id}
                                type="button"
                                onClick={() =>
                                    form.setData(
                                        'body',
                                        form.data.body.slice(0, mention.index) + `@${member.name.split(' ')[0]} `,
                                    )
                                }
                                className={suggestion}
                            >
                                {member.name}
                            </button>
                        ))}
                </div>
            )}
            {form.errors.body && <p className="m-0 px-3 pb-2 text-[13px] text-bad">{form.errors.body}</p>}
            <div className="flex items-center gap-2 px-3 pb-2.5">
                <span className="mr-auto flex items-center gap-1.5 text-xs text-ink-muted">
                    {mode === 'reply' ? (
                        <>
                            <Kbd>/</Kbd> saved replies
                            {support && conversation.status === 'open' && ' · sending moves it to Waiting'}
                        </>
                    ) : (
                        'Only your team sees notes'
                    )}
                </span>
                {mode === 'reply' && (
                    <Button
                        variant="secondary"
                        size="sm"
                        disabled={form.processing || form.data.body.trim() === ''}
                        onClick={() => send(true)}
                    >
                        {support ? 'Send and close' : 'Send and archive'}
                    </Button>
                )}
                <Button type="submit" size="sm" disabled={form.processing || form.data.body.trim() === ''}>
                    {mode === 'reply' ? 'Send' : 'Add note'}
                    <span className="text-[11px] opacity-70">⌘↵</span>
                </Button>
            </div>
        </form>
    );
});

const suggestion =
    'cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-[13px] hover:bg-fill';
