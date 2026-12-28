import { useForm } from '@inertiajs/react';
import { type Ref, useImperativeHandle, useRef, useState } from 'react';

import Button from '@/components/ui/Button';
import FileChip from '@/components/inboxes/FileChip';
import Icon from '@/components/ui/Icon';
import { Kbd } from '@/components/ui/primitives';
import type { Member, Pane } from '@/components/inboxes/ConversationPane';

export interface ComposerHandle {
    focus: (mode: 'reply' | 'note') => void;
}

const maxBytes = 25 * 1024 * 1024;

/** Why the files can't go out, or null when they can. */
function refusal(files: File[], refusedTypes: string[]) {
    for (const file of files) {
        const type = file.name.includes('.') ? file.name.split('.').pop()!.toLowerCase() : '';
        if (refusedTypes.includes(type)) {
            return `Email providers refuse .${type} files. Remove it, or send a link instead.`;
        }
    }
    if (files.length > 20) {
        return 'A reply can have up to 20 files.';
    }

    return files.reduce((total, file) => total + file.size, 0) > maxBytes
        ? 'Files can add up to 25 MB per reply. Remove one, or send a link instead.'
        : null;
}

const suggestion = 'cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-ui hover:bg-fill';

export default function ReplyComposer({
    ref,
    pane,
    members,
    path,
}: {
    ref?: Ref<ComposerHandle>;
    pane: Pane;
    members: Member[];
    path: string;
}) {
    const { conversation, inbox, saved_replies } = pane;
    const [mode, setMode] = useState<'reply' | 'note'>('reply');
    const field = useRef<HTMLTextAreaElement>(null);
    const form = useForm<{ body: string; close: boolean; attachments: File[] }>({
        body: '',
        close: false,
        attachments: [],
    });
    const picker = useRef<HTMLInputElement>(null);
    const [dragging, setDragging] = useState(false);
    const files = form.data.attachments;
    const refused = refusal(files, pane.refused_types);
    const empty = form.data.body.trim() === '' && (mode === 'note' || files.length === 0);
    const blocked = form.processing || empty || (mode === 'reply' && refused !== null);
    const attach = (added: FileList) => {
        if (mode === 'reply' && added.length > 0) {
            form.clearErrors('attachments');
            form.setData('attachments', [...files, ...added]);
        }
    };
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

    const fill = (reply: { body: string }) =>
        form.setData(
            'body',
            reply.body
                .replaceAll('{{contact.name}}', conversation.customer_name ?? '')
                .replaceAll('{{conversation.number}}', String(conversation.number)),
        );
    const send = (close = false) => {
        if (blocked) {
            return;
        }
        form.transform((data) => (mode === 'reply' ? { ...data, close } : { body: data.body }));
        form.post(`${path}/${mode === 'reply' ? 'replies' : 'notes'}`, {
            preserveScroll: true,
            preserveState: true,
            // As JSON, a reply without files would send an empty list, which isn't an upload.
            forceFormData: mode === 'reply',
            onSuccess: () => form.reset(),
        });
    };
    const tab = (value: 'reply' | 'note', text: string, key: string) => (
        <button
            type="button"
            onClick={() => setMode(value)}
            className={`flex cursor-pointer items-center gap-1.5 border-0 border-b-2 bg-transparent px-2 py-2 text-ui font-semibold ${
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
            <p className="m-0 rounded-card border border-line bg-surface px-4 py-3 text-ui text-ink-muted">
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
            onDragOver={(event) => {
                if (mode === 'reply' && event.dataTransfer.types.includes('Files')) {
                    event.preventDefault();
                    setDragging(true);
                }
            }}
            onDragLeave={(event) => {
                if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
                    setDragging(false);
                }
            }}
            onDrop={(event) => {
                setDragging(false);
                if (mode === 'reply' && event.dataTransfer.files.length > 0) {
                    event.preventDefault();
                    attach(event.dataTransfer.files);
                }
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
                onPaste={(event) => {
                    if (
                        mode === 'reply' &&
                        event.clipboardData.files.length > 0 &&
                        !event.clipboardData.types.includes('text/plain')
                    ) {
                        event.preventDefault();
                        attach(event.clipboardData.files);
                    }
                }}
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
                <div className="px-3 pb-2 text-ui whitespace-pre-wrap text-ink-muted">{inbox.signature}</div>
            )}
            {(matches.length > 0 || people.length > 0) && (
                <div className="absolute bottom-14 left-3 z-10 flex min-w-56 flex-col rounded-control border border-line bg-surface p-1 shadow-float">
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
            {mode === 'reply' && files.length > 0 && (
                <div className="flex flex-wrap gap-2 px-3 pb-2">
                    {files.map((file, index) => (
                        <FileChip
                            key={index}
                            name={file.name}
                            size={file.size}
                            onRemove={() =>
                                form.setData(
                                    'attachments',
                                    files.filter((_, other) => other !== index),
                                )
                            }
                        />
                    ))}
                </div>
            )}
            {mode === 'reply' && (refused ?? form.errors.attachments) && (
                <p role="alert" className="m-0 px-3 pb-2 text-ui text-bad">
                    {refused ?? form.errors.attachments}
                </p>
            )}
            {dragging && (
                <div className="absolute inset-0 z-20 flex items-center justify-center rounded-card border-2 border-dashed border-primary bg-surface/90 text-sm font-semibold">
                    Drop files to attach
                </div>
            )}
            {form.errors.body && <p className="m-0 px-3 pb-2 text-ui text-bad">{form.errors.body}</p>}
            <div className="flex items-center gap-2 px-3 pb-2.5">
                {mode === 'reply' && (
                    <>
                        <input
                            ref={picker}
                            type="file"
                            multiple
                            hidden
                            onChange={(event) => {
                                if (event.target.files) {
                                    attach(event.target.files);
                                }
                                event.target.value = '';
                            }}
                        />
                        <button
                            type="button"
                            aria-label="Attach files"
                            title="Attach files"
                            onClick={() => picker.current?.click()}
                            className="flex cursor-pointer items-center rounded-control border-0 bg-transparent p-1.5 text-ink-muted hover:bg-fill hover:text-ink"
                        >
                            <Icon name="paperclip" className="size-4" />
                        </button>
                    </>
                )}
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
                    <Button variant="secondary" size="sm" disabled={blocked} onClick={() => send(true)}>
                        {support ? 'Send and close' : 'Send and archive'}
                    </Button>
                )}
                <Button type="submit" size="sm" disabled={blocked}>
                    {mode === 'reply' ? 'Send' : 'Add note'}
                    <span className="text-[11px] opacity-70">⌘↵</span>
                </Button>
            </div>
        </form>
    );
}
