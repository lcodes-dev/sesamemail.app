import { Link, router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import Pill from '@/components/Pill';
import PriorityBars from '@/components/PriorityBars';
import { initials } from '@/components/Shell';
import AppLayout from '@/layouts/AppLayout';
import { day, when } from '@/lib/format';
import { usePollWhile, useWorkspace } from '@/lib/hooks';
import type { Conversation, ConversationMessage, ConversationStatus, InboxKind, Priority } from '@/types';

interface Props {
    conversation: Conversation;
    inbox: { id: string; name: string; kind: InboxKind; address: string; signature: string | null };
    messages: ConversationMessage[];
    deliveries: Record<string, Delivery>;
    members: { id: string; name: string }[];
    contact: { id: string; email: string; name: string | null; status: string; since: string; lists: string[] } | null;
    sent: { ses_message_id: string; subject: string | null; sent_at: string; events: string[] }[];
    previous: Conversation[];
    saved_replies: { id: string; name: string; body: string }[];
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
const priorities: Priority[] = ['none', 'low', 'medium', 'high', 'urgent'];
const shown = ['delivery', 'open', 'click', 'bounce', 'complaint'];
const select =
    'h-9 cursor-pointer rounded-control border border-line bg-surface px-2.5 text-[13px] font-semibold outline-none';

export default function Show(props: Props) {
    const { conversation, inbox, messages, members, contact, sent, previous } = props;
    const { base } = useWorkspace();
    const path = `${base}/conversations/${conversation.id}`;
    const change = (data: Record<string, string | boolean>) =>
        router.put(path, data, { preserveScroll: true, preserveState: true });

    const support = inbox.kind === 'support';
    const [watching, setWatching] = useState<string | null>(null);
    const watched = watching ? props.deliveries[watching] : undefined;
    const wentOut = watched?.status === 'sent' || watched?.status === 'delivered';

    usePollWhile(true, 10000, ['conversation', 'messages', 'deliveries']);
    usePollWhile(watching !== null && !wentOut, 3000, ['conversation', 'deliveries']);

    return (
        <AppLayout title={`#${conversation.number} ${conversation.subject}`}>
            <div className="mb-4 flex flex-wrap items-center gap-3">
                <div className="mr-auto min-w-0">
                    <div className="text-[13px] text-ink-muted">
                        <Link href={`${base}/inboxes`} className="text-ink-muted">
                            Inbox
                        </Link>{' '}
                        / {inbox.name}
                        {support && (
                            <>
                                {' '}
                                / <span className="font-mono">#{conversation.number}</span>
                            </>
                        )}
                    </div>
                    <h1 className="truncate text-2xl font-extrabold tracking-tight">{conversation.subject}</h1>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    {conversation.status === 'spam' ? (
                        <Button variant="secondary" onClick={() => change({ status: 'open' })}>
                            Not spam
                        </Button>
                    ) : !support ? (
                        <Button
                            variant="secondary"
                            onClick={() => change({ status: conversation.status === 'closed' ? 'open' : 'closed' })}
                        >
                            {conversation.status === 'closed' ? 'Move back to inbox' : 'Archive'}
                        </Button>
                    ) : (
                        <span className="flex h-9 items-center rounded-control border border-line bg-surface p-0.5">
                            {statuses.map(({ status, label }) => (
                                <button
                                    key={status}
                                    type="button"
                                    onClick={() => change({ status })}
                                    className={`h-full cursor-pointer rounded-lg border-0 px-3 text-[13px] font-semibold ${
                                        conversation.status === status
                                            ? 'bg-fill text-ink'
                                            : 'bg-transparent text-ink-muted'
                                    }`}
                                >
                                    {label}
                                </button>
                            ))}
                        </span>
                    )}

                    {support && (
                        <label className="flex items-center gap-1.5">
                            <PriorityBars priority={conversation.priority} />
                            <select
                                aria-label="Priority"
                                value={conversation.priority}
                                onChange={(event) => change({ priority: event.target.value })}
                                className={select}
                            >
                                {priorities.map((priority) => (
                                    <option key={priority} value={priority}>
                                        {priority === 'none' ? 'No priority' : `Priority ${priority}`}
                                    </option>
                                ))}
                            </select>
                        </label>
                    )}

                    {support && (
                        <select
                            aria-label="Assignee"
                            value={conversation.assignee_id ?? ''}
                            onChange={(event) =>
                                change(event.target.value ? { assignee_id: event.target.value } : { unassign: true })
                            }
                            className={select}
                        >
                            <option value="">Unassigned</option>
                            {members.map((member) => (
                                <option key={member.id} value={member.id}>
                                    {member.name}
                                </option>
                            ))}
                        </select>
                    )}

                    <Button variant="secondary" onClick={() => router.put(path, { unread: true })}>
                        Mark unread
                    </Button>

                    {conversation.status !== 'spam' && (
                        <Button variant="secondary" onClick={() => change({ status: 'spam' })}>
                            Spam
                        </Button>
                    )}
                </div>
            </div>

            <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_300px]">
                <div className="flex flex-col gap-3">
                    {messages.map((message) => (
                        <Message
                            key={message.id}
                            message={message}
                            delivery={props.deliveries[message.id]}
                            customer={conversation}
                            path={path}
                        />
                    ))}
                    {wentOut && support && (
                        <SentNotice
                            waiting={conversation.status === 'waiting'}
                            customer={conversation.customer_name ?? conversation.customer_email}
                            onClose={() => {
                                change({ status: 'closed' });
                                setWatching(null);
                            }}
                            onDismiss={() => setWatching(null)}
                        />
                    )}
                    <Composer {...props} path={path} onSent={setWatching} />
                </div>

                <aside className="flex flex-col gap-3">
                    <Card flush>
                        <div className="flex items-center gap-3 border-b border-line p-4">
                            <Avatar name={conversation.customer_name ?? conversation.customer_email} />
                            <div className="min-w-0">
                                <div className="truncate font-bold">
                                    {conversation.customer_name ?? conversation.customer_email}
                                </div>
                                <div className="truncate text-[13px] text-ink-muted">{conversation.customer_email}</div>
                            </div>
                        </div>
                        {contact && (
                            <dl className="grid grid-cols-[72px_1fr] gap-x-3 gap-y-2.5 p-4 text-[13px]">
                                <dt className="text-ink-muted">Lists</dt>
                                <dd className="flex flex-wrap gap-1">
                                    {contact.lists.length === 0
                                        ? '—'
                                        : contact.lists.map((list) => (
                                              <span key={list} className="rounded bg-fill px-1.5 font-semibold">
                                                  {list}
                                              </span>
                                          ))}
                                </dd>
                                <dt className="text-ink-muted">Status</dt>
                                <dd>
                                    <Pill status={contact.status}>{contact.status}</Pill>
                                </dd>
                                <dt className="text-ink-muted">Since</dt>
                                <dd>{day(contact.since)}</dd>
                            </dl>
                        )}
                    </Card>

                    {sent.length > 0 && (
                        <Card title="Emails we sent" flush>
                            {sent.map((email) => (
                                <div
                                    key={email.ses_message_id}
                                    className="flex items-center gap-2 border-t border-line px-4 py-2.5 first:border-t-0"
                                >
                                    <div className="mr-auto min-w-0">
                                        <div className="truncate text-[13px] font-semibold">
                                            {email.subject ?? 'Email'}
                                        </div>
                                        <div className="text-xs text-ink-muted">{day(email.sent_at)}</div>
                                    </div>
                                    {email.events
                                        .filter((event) => shown.includes(event))
                                        .map((event) => (
                                            <Pill key={event} status={event === 'bounce' ? 'bounced' : event}>
                                                {label(event)}
                                            </Pill>
                                        ))}
                                </div>
                            ))}
                        </Card>
                    )}

                    {previous.length > 0 && (
                        <Card title="Previous conversations" flush>
                            {previous.map((earlier) => (
                                <Link
                                    key={earlier.id}
                                    href={`${base}/conversations/${earlier.id}`}
                                    className="flex items-center gap-3 border-t border-line px-4 py-2.5 text-ink first:border-t-0 hover:bg-fill"
                                >
                                    <span className="font-mono text-xs text-ink-muted">#{earlier.number}</span>
                                    <span className="mr-auto min-w-0">
                                        <span className="block truncate text-[13px] font-semibold">
                                            {earlier.subject}
                                        </span>
                                        <span className="text-xs text-ink-muted">{day(earlier.last_message_at)}</span>
                                    </span>
                                    <Pill tone="neutral">{earlier.status}</Pill>
                                </Link>
                            ))}
                        </Card>
                    )}
                </aside>
            </div>
        </AppLayout>
    );
}

function label(event: string) {
    return { delivery: 'Delivered', open: 'Opened', click: 'Clicked', bounce: 'Bounced', complaint: 'Complained' }[
        event
    ];
}

function Avatar({ name, tone = 'bg-fill' }: { name: string; tone?: string }) {
    return (
        <span className={`grid size-9 shrink-0 place-items-center rounded-full text-xs font-bold ${tone}`}>
            {initials(name)}
        </span>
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
    customer: Conversation;
    path: string;
}) {
    const [images, setImages] = useState(false);
    const note = message.kind === 'note';
    const ours = message.kind === 'outbound';
    const name = message.author_label ?? message.from_name ?? message.from_email;
    const hasImages = message.html !== null && /<img\b/i.test(message.html);
    const body =
        message.html && images ? (
            // Sanitised on receipt; images stay off until asked so trackers don't fire on open.
            <div className="prose-email" dangerouslySetInnerHTML={{ __html: message.html }} />
        ) : (
            <div className="whitespace-pre-wrap">{message.text}</div>
        );

    return (
        <article
            className={`rounded-card border p-4 shadow-card ${note ? 'border-primary/40 bg-primary/10' : 'border-line bg-surface'}`}
        >
            <header className="mb-3 flex gap-3">
                <Avatar name={name} tone={ours || note ? 'bg-primary/40' : 'bg-fill'} />
                <div className="mr-auto min-w-0 text-[13px]">
                    <div className="flex flex-wrap items-center gap-1.5">
                        <b className="text-sm">{name}</b>
                        {note ? (
                            <span className="rounded-full bg-primary/30 px-2 text-xs font-semibold">Internal note</span>
                        ) : (
                            <span className="text-ink-muted">{message.from_email}</span>
                        )}
                    </div>
                    <div className="text-ink-muted">
                        {note
                            ? `Only your team sees this. Not sent to ${customer.customer_name ?? customer.customer_email}.`
                            : `to ${ours ? (customer.customer_name ?? customer.customer_email) : message.to_addresses.join(', ')}`}
                    </div>
                </div>
                <div className="flex flex-col items-end gap-1">
                    <time className="text-xs whitespace-nowrap text-ink-muted">{when(message.created_at)}</time>
                    {delivery && (
                        <Pill tone={deliveryLabels[delivery.status].tone}>{deliveryLabels[delivery.status].label}</Pill>
                    )}
                </div>
            </header>

            <div className="flex flex-col gap-3 pl-12 text-sm leading-relaxed">
                {delivery?.status === 'failed' && (
                    <div className="flex items-center gap-3 rounded-lg bg-bad-bg px-3 py-2 text-[13px] text-bad">
                        <span className="mr-auto">Not delivered{delivery.detail ? `: ${delivery.detail}` : '.'}</span>
                        <Button
                            variant="secondary"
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

function SentNotice({
    waiting,
    customer,
    onClose,
    onDismiss,
}: {
    waiting: boolean;
    customer: string;
    onClose: () => void;
    onDismiss: () => void;
}) {
    return (
        <div
            role="status"
            className="flex flex-wrap items-center gap-3 rounded-card border border-line bg-ok-bg px-4 py-3 text-[13.5px]"
        >
            <span className="mr-auto">
                <b className="block">Your reply was sent to {customer}.</b>
                {waiting
                    ? 'The conversation is now waiting for their answer. Close it if nothing else is needed.'
                    : 'It left Sesame and is on its way.'}
            </span>
            {waiting && <Button onClick={onClose}>Close conversation</Button>}
            <Button variant="secondary" onClick={onDismiss}>
                {waiting ? 'Keep waiting' : 'OK'}
            </Button>
        </div>
    );
}

function Composer({
    conversation,
    inbox,
    members,
    saved_replies,
    path,
    onSent,
}: Props & { path: string; onSent: (id: string) => void }) {
    const [mode, setMode] = useState<'reply' | 'note'>('reply');
    const form = useForm({ body: '' });
    const slash = mode === 'reply' && form.data.body.startsWith('/');
    const query = form.data.body.slice(1).toLowerCase();
    const matches = slash ? saved_replies.filter((reply) => reply.name.toLowerCase().includes(query)) : [];
    const mention = mode === 'note' ? /@(\w*)$/.exec(form.data.body) : null;
    const people = mention
        ? members.filter((member) => member.name.toLowerCase().startsWith(mention[1].toLowerCase()))
        : [];
    const fill = (reply: { body: string }) =>
        form.setData(
            'body',
            reply.body
                .replaceAll('{{contact.name}}', conversation.customer_name ?? '')
                .replaceAll('{{conversation.number}}', String(conversation.number)),
        );
    const send = () =>
        form.post(`${path}/${mode === 'reply' ? 'replies' : 'notes'}`, {
            preserveScroll: true,
            onSuccess: (page) => {
                form.reset();
                if (mode === 'reply') {
                    const replies = (page.props.messages as ConversationMessage[]).filter(
                        (message) => message.kind === 'outbound',
                    );
                    const latest = replies[replies.length - 1];
                    if (latest) {
                        onSent(latest.id);
                    }
                }
            },
        });
    const tab = (value: 'reply' | 'note', text: string) => (
        <button
            type="button"
            onClick={() => setMode(value)}
            className={`cursor-pointer border-0 border-b-2 bg-transparent px-3 py-2.5 text-sm font-semibold ${
                mode === value ? 'border-ink text-ink' : 'border-transparent text-ink-muted'
            }`}
        >
            {text}
        </button>
    );

    if (conversation.status === 'spam') {
        return null;
    }

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault();
                send();
            }}
            className={`relative rounded-card border shadow-card ${mode === 'note' ? 'border-primary/40 bg-primary/10' : 'border-line bg-surface'}`}
        >
            <div className="flex border-b border-line px-2">
                {tab('reply', '↩ Reply')}
                {tab('note', '🔒 Note')}
            </div>
            {mode === 'reply' && (
                <div className="border-b border-line px-4 py-2.5 text-[13px]">
                    <div>
                        <span className="inline-block w-12 text-ink-muted">From</span>
                        <b>{inbox.address}</b>
                    </div>
                    <div className="mt-1.5">
                        <span className="inline-block w-12 text-ink-muted">To</span>
                        <span className="rounded-full bg-fill px-2 py-0.5">
                            <b>{conversation.customer_name ?? conversation.customer_email}</b>{' '}
                            <span className="text-ink-muted">{conversation.customer_email}</span>
                        </span>
                    </div>
                </div>
            )}
            <textarea
                value={form.data.body}
                onChange={(event) => form.setData('body', event.target.value)}
                onKeyDown={(event) => {
                    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
                        send();
                    }
                }}
                placeholder={
                    mode === 'reply' ? 'Write your reply…' : 'Write a note for your team. Type @ to mention someone.'
                }
                rows={5}
                className="block w-full resize-y border-0 bg-transparent px-4 py-3 text-sm outline-none"
            />
            {mode === 'reply' && inbox.signature && (
                <div className="px-4 pb-3 text-sm whitespace-pre-wrap text-ink-muted">{inbox.signature}</div>
            )}
            {(matches.length > 0 || people.length > 0) && (
                <div className="absolute bottom-14 left-4 z-10 flex min-w-56 flex-col rounded-[10px] border border-line bg-surface p-1 shadow-float">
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
            {form.errors.body && <p className="px-4 pb-2 text-[13px] text-bad">{form.errors.body}</p>}
            <div className="flex items-center gap-3 border-t border-line px-4 py-2.5">
                <span className="mr-auto text-[13px] text-ink-muted">
                    {mode === 'reply' ? (
                        <>
                            Type <kbd className="rounded bg-fill px-1 font-mono">/</kbd> for saved replies
                        </>
                    ) : (
                        'Only your team sees notes'
                    )}
                </span>
                <Button type="submit" size="sm" disabled={form.processing || form.data.body.trim() === ''}>
                    {mode === 'reply' ? 'Send' : 'Add note'}
                </Button>
            </div>
        </form>
    );
}

const suggestion =
    'cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-[13px] hover:bg-fill';
