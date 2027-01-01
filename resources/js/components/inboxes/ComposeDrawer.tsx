import { useForm } from '@inertiajs/react';
import { useRef, useState } from 'react';

import FileChip from '@/components/inboxes/FileChip';
import { attachmentRefusal } from '@/components/inboxes/attachments';
import type { InboxRow } from '@/components/inboxes/InboxSelector';
import Button from '@/components/ui/Button';
import Dialog from '@/components/ui/Dialog';
import { FormDrawer } from '@/components/ui/Drawer';
import Field, { SelectField, TextareaField } from '@/components/ui/Field';
import Icon from '@/components/ui/Icon';
import { useWorkspace } from '@/lib/hooks';

interface SavedReply {
    id: string;
    name: string;
    body: string;
}

const suggestion = 'cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-ui hover:bg-fill';

export default function ComposeDrawer({
    inboxes,
    defaultInboxId,
    savedReplies,
    refusedTypes,
    onClose,
}: {
    inboxes: InboxRow[];
    defaultInboxId?: string;
    savedReplies: SavedReply[];
    refusedTypes: string[];
    onClose: () => void;
}) {
    const { base } = useWorkspace();
    const bodyField = useRef<HTMLTextAreaElement>(null);
    const picker = useRef<HTMLInputElement>(null);
    const [confirming, setConfirming] = useState(false);
    const form = useForm<{ inbox_id: string; to: string; subject: string; body: string; attachments: File[] }>({
        inbox_id: inboxes.some((inbox) => inbox.id === defaultInboxId)
            ? (defaultInboxId ?? '')
            : (inboxes[0]?.id ?? ''),
        to: '',
        subject: '',
        body: '',
        attachments: [],
    });
    const inbox = inboxes.find((row) => row.id === form.data.inbox_id);
    const files = form.data.attachments;
    const refused = attachmentRefusal(files, refusedTypes);
    const dirty =
        form.data.to.trim() !== '' ||
        form.data.subject.trim() !== '' ||
        form.data.body.trim() !== '' ||
        files.length > 0;
    const valid =
        form.data.inbox_id !== '' &&
        form.data.to.trim() !== '' &&
        form.data.subject.trim() !== '' &&
        (form.data.body.trim() !== '' || files.length > 0) &&
        refused === null;
    const slash = form.data.body.startsWith('/');
    const query = form.data.body.slice(1).toLowerCase();
    const matches = slash ? savedReplies.filter((reply) => reply.name.toLowerCase().includes(query)) : [];
    const attach = (added: FileList) => {
        if (added.length > 0) {
            form.clearErrors('attachments');
            form.setData('attachments', [...files, ...added]);
        }
    };
    const fill = (reply: SavedReply) => {
        form.setData('body', reply.body.replaceAll('{{contact.name}}', '').replaceAll('{{conversation.number}}', ''));
        bodyField.current?.focus();
    };
    const submit = () => {
        if (!valid || form.processing) {
            return;
        }
        form.post(`${base}/conversations`, {
            forceFormData: true,
            preserveScroll: true,
            onSuccess: onClose,
        });
    };
    const requestClose = () => {
        if (dirty) {
            setConfirming(true);
        } else {
            onClose();
        }
    };

    return (
        <>
            <FormDrawer
                title="New email"
                subtitle={inbox ? `${inbox.name} · ${inbox.address}` : undefined}
                onClose={requestClose}
                onSubmit={submit}
                submitLabel={
                    <>
                        Send <span className="text-[11px] opacity-70">⌘↵</span>
                    </>
                }
                submitting={form.processing}
                disabled={!valid}
            >
                <SelectField
                    label="From"
                    value={form.data.inbox_id}
                    onChange={(event) => form.setData('inbox_id', event.target.value)}
                    error={form.errors.inbox_id}
                >
                    {inboxes.map((row) => (
                        <option key={row.id} value={row.id}>
                            {row.name} — {row.address}
                        </option>
                    ))}
                </SelectField>
                <Field
                    label="To"
                    type="email"
                    autoFocus
                    autoCapitalize="none"
                    spellCheck={false}
                    placeholder="customer@example.com"
                    value={form.data.to}
                    onChange={(event) => form.setData('to', event.target.value)}
                    error={form.errors.to}
                />
                <Field
                    label="Subject"
                    placeholder="How can we help?"
                    value={form.data.subject}
                    onChange={(event) => form.setData('subject', event.target.value)}
                    error={form.errors.subject}
                />
                <div className="relative">
                    <TextareaField
                        label="Body"
                        rows={9}
                        placeholder="Write your email… Type / for a saved reply."
                        value={form.data.body}
                        onChange={(event) => form.setData('body', event.target.value)}
                        onKeyDown={(event) => {
                            if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
                                event.preventDefault();
                                submit();
                            }
                        }}
                        error={form.errors.body}
                        ref={bodyField}
                    />
                    {matches.length > 0 && (
                        <div className="absolute top-full left-0 z-20 mt-1 flex w-full min-w-56 flex-col rounded-control border border-line bg-surface p-1 shadow-float">
                            {matches.map((reply) => (
                                <button key={reply.id} type="button" onClick={() => fill(reply)} className={suggestion}>
                                    {reply.name}
                                </button>
                            ))}
                        </div>
                    )}
                </div>
                {inbox?.signature && form.data.body !== '' && (
                    <div className="-mt-2 px-1 text-ui whitespace-pre-wrap text-ink-muted">{inbox.signature}</div>
                )}
                <div className="flex flex-wrap items-center gap-2">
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
                        onClick={() => picker.current?.click()}
                        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-control border border-line bg-transparent px-2.5 text-ui font-semibold text-ink hover:bg-fill"
                    >
                        <Icon name="paperclip" className="size-3.5" />
                        Attach files
                    </button>
                    <span className="text-xs text-ink-muted">Up to 25 MB</span>
                </div>
                {files.length > 0 && (
                    <div className="flex flex-wrap gap-2">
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
                {(refused ?? form.errors.attachments) && (
                    <p role="alert" className="m-0 text-ui text-bad">
                        {refused ?? form.errors.attachments}
                    </p>
                )}
            </FormDrawer>
            {confirming && (
                <Dialog
                    title="Discard this email?"
                    lead="You've written something that hasn't been sent."
                    onClose={() => setConfirming(false)}
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setConfirming(false)}>
                                Keep editing
                            </Button>
                            <Button variant="danger" onClick={onClose}>
                                Discard
                            </Button>
                        </>
                    }
                />
            )}
        </>
    );
}
