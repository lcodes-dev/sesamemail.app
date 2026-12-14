import { Link } from '@inertiajs/react';

import { Avatar } from '@/components/ui/primitives';
import Button from '@/components/ui/Button';
import { eventLabel } from '@/components/EventPill';
import Icon from '@/components/ui/Icon';
import Pill from '@/components/ui/Pill';
import { useToast } from '@/components/ui/Toast';
import { IconButton, type Pane, conversationHref } from '@/components/inboxes/ConversationPane';
import { deliveryLabels } from '@/components/inboxes/MessageCard';
import { day } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

const shown = ['delivery', 'open', 'click', 'bounce', 'complaint'];

export default function CustomerPanel({ pane, onClose }: { pane: Pane; onClose: () => void }) {
    const { conversation, contact, sent, previous, messages, deliveries } = pane;
    const { base } = useWorkspace();
    const toast = useToast();
    const support = pane.inbox.kind === 'support';
    const name = conversation.customer_name ?? conversation.customer_email;
    const first = name.split(' ')[0];
    const fromThem = messages.filter((message) => message.kind === 'inbound').length;
    const ours = messages.filter((message) => message.kind === 'outbound');
    const lastReply = ours.length > 0 ? deliveries[ours[ours.length - 1].id] : undefined;
    const row = 'grid grid-cols-[84px_minmax(0,1fr)] items-center gap-x-3 gap-y-2.5 text-ui';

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
                                <div className="truncate text-ui font-semibold">{email.subject ?? 'Email'}</div>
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
                    <p className="m-0 text-ui text-ink-muted">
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
                                <span className="block truncate text-ui font-semibold">{earlier.subject}</span>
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
