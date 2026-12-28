import { router } from '@inertiajs/react';
import { useState } from 'react';

import { Avatar } from '@/components/ui/primitives';
import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import Notice from '@/components/ui/Notice';
import Pill from '@/components/ui/Pill';
import { when } from '@/lib/format';
import FileChip from '@/components/inboxes/FileChip';
import type { Attachment, ConversationMessage } from '@/types';

export interface Delivery {
    status: 'sending' | 'sent' | 'delivered' | 'failed';
    detail: string | null;
}

export const deliveryLabels = {
    sending: { label: 'Sending', tone: 'neutral' },
    sent: { label: 'Sent', tone: 'neutral' },
    delivered: { label: 'Delivered', tone: 'ok' },
    failed: { label: 'Failed', tone: 'bad' },
} as const;

export default function MessageCard({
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
    const fileURL = (index: number) => `${path}/attachment?message=${message.id}&index=${index}`;
    const files = message.attachments.map((file, index) => ({ ...file, index })).filter((file) => !file.inline);
    const body = message.html ? (
        // Sanitised on receipt; images stay off until asked so trackers don't fire on open.
        <div
            className="prose-email"
            dangerouslySetInnerHTML={{
                __html: images
                    ? withOwnImages(message.html, message.files_gone ? [] : message.attachments, fileURL)
                    : withoutImages(message.html),
            }}
        />
    ) : (
        <div className="whitespace-pre-wrap">{message.text}</div>
    );

    return (
        <article
            className={`rounded-card border px-4 py-3.5 shadow-card ${note ? 'border-primary/40 bg-primary/10' : 'border-line bg-surface'}`}
        >
            <header className="mb-1.5 flex items-center gap-2.5">
                <Avatar name={name} size="size-8 text-[11px]" tone={ours || note ? 'bg-primary/40' : 'bg-fill'} />
                <div className="mr-auto flex min-w-0 items-center gap-1.5 text-ui">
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
                    <Notice
                        tone="bad"
                        action={
                            <Button
                                variant="secondary"
                                size="sm"
                                onClick={() =>
                                    router.post(`${path}/retries`, { message_id: message.id }, { preserveScroll: true })
                                }
                            >
                                Retry
                            </Button>
                        }
                    >
                        Not delivered{delivery.detail ? `: ${delivery.detail}` : '.'}
                    </Notice>
                )}
                {message.kind === 'inbound' && message.verdicts.dmarc && (
                    <Notice tone="warn" className="text-warn">
                        ⚠ Failed DMARC. This sender may be spoofed, so check before acting on anything it asks.
                    </Notice>
                )}
                {hasImages && !images && (
                    <Notice tone="neutral" className="text-ink-muted">
                        Images are hidden ·{' '}
                        <button
                            type="button"
                            onClick={() => setImages(true)}
                            className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline"
                        >
                            Show images
                        </button>
                    </Notice>
                )}
                {body}
                {files.length > 0 && (
                    <div className="flex flex-wrap gap-2">
                        {files.map((file) => (
                            <FileChip
                                key={file.index}
                                name={file.filename}
                                size={file.size}
                                href={fileURL(file.index)}
                                gone={message.files_gone}
                            />
                        ))}
                    </div>
                )}
            </div>
        </article>
    );
}

function withoutImages(html: string) {
    return html.replace(/<img\b[^>]*>/gi, (tag) => tag.replace(/\s(src|srcset)\s*=/gi, ' data-blocked-$1='));
}

/** Points the images the message carries itself, written as cid:, at the files they are. */
function withOwnImages(html: string, attachments: Attachment[], fileURL: (index: number) => string) {
    return html.replace(/(\ssrc\s*=\s*["']?)cid:([^"'\s>]+)/gi, (whole, start: string, id: string) => {
        const index = attachments.findIndex((file) => file.content_id === id || file.content_id === decode(id));

        return index < 0 ? whole : start + fileURL(index).replaceAll('&', '&amp;');
    });
}

function decode(id: string) {
    try {
        return decodeURIComponent(id.replaceAll('&amp;', '&'));
    } catch {
        return id;
    }
}
