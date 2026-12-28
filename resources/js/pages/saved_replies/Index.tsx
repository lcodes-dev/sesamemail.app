import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/ui/Button';
import { FormDrawer } from '@/components/ui/Drawer';
import { useInsert } from '@/components/email/VariableField';
import Variables from '@/components/email/Variables';
import Field, { TextareaField } from '@/components/ui/Field';
import { Kbd } from '@/components/ui/primitives';
import Menu from '@/components/ui/Menu';
import PageHeader from '@/components/ui/PageHeader';
import AppLayout from '@/layouts/AppLayout';
import { useWorkspace } from '@/lib/hooks';

interface SavedReply {
    id: string;
    name: string;
    body: string;
}

export default function Index({ saved_replies }: { saved_replies: SavedReply[] }) {
    const { base } = useWorkspace();
    const [editing, setEditing] = useState<SavedReply | 'new' | null>(null);

    return (
        <AppLayout title="Saved replies" parent={{ label: 'Inbox', href: `${base}/inboxes` }}>
            <PageHeader
                title="Saved replies"
                description={
                    <>
                        Answers your team sends often. Type <Kbd>/</Kbd> in a reply to use one.
                    </>
                }
                actions={<Button onClick={() => setEditing('new')}>Add saved reply</Button>}
            />

            <div className="max-w-[760px] overflow-hidden rounded-card border border-line bg-surface shadow-card">
                {saved_replies.length === 0 ? (
                    <p className="m-0 px-4 py-8 text-center text-sm text-ink-muted">
                        No saved replies yet. Add the answers you find yourself typing twice.
                    </p>
                ) : (
                    saved_replies.map((reply) => (
                        <div
                            key={reply.id}
                            className="flex items-start gap-3 border-t border-line px-4 py-3 first:border-t-0"
                        >
                            <button
                                type="button"
                                onClick={() => setEditing(reply)}
                                className="min-w-0 flex-1 cursor-pointer border-0 bg-transparent p-0 text-left"
                            >
                                <span className="block text-sm font-semibold text-ink">/{reply.name}</span>
                                <span className="block truncate text-ui text-ink-muted">{reply.body}</span>
                            </button>
                            <Menu
                                label={`Actions for ${reply.name}`}
                                items={[
                                    { label: 'Edit', onSelect: () => setEditing(reply) },
                                    {
                                        label: 'Delete',
                                        danger: true,
                                        onSelect: () =>
                                            router.delete(`${base}/saved-replies/${reply.id}`, {
                                                preserveScroll: true,
                                            }),
                                    },
                                ]}
                            />
                        </div>
                    ))
                )}
            </div>

            {editing && (
                <Editor
                    reply={editing === 'new' ? null : editing}
                    path={`${base}/saved-replies`}
                    onClose={() => setEditing(null)}
                />
            )}
        </AppLayout>
    );
}

function Editor({ reply, path, onClose }: { reply: SavedReply | null; path: string; onClose: () => void }) {
    const form = useForm({ name: reply?.name ?? '', body: reply?.body ?? '' });
    const { field, insert, onFocus } = useInsert(form.data.body, (body) => form.setData('body', body));
    const submit = () => {
        const options = { preserveScroll: true, onSuccess: onClose };
        if (reply) {
            form.put(`${path}/${reply.id}`, options);
        } else {
            form.post(path, options);
        }
    };

    return (
        <FormDrawer
            title={reply ? `Edit ${reply.name}` : 'Add saved reply'}
            onClose={onClose}
            onSubmit={submit}
            submitLabel="Save"
            submitting={form.processing}
        >
            <Field
                label="Name"
                autoFocus
                placeholder="refund"
                value={form.data.name}
                onChange={(event) => form.setData('name', event.target.value)}
                error={form.errors.name}
            />
            <TextareaField
                label="Reply"
                rows={8}
                value={form.data.body}
                onChange={(event) => form.setData('body', event.target.value)}
                error={form.errors.body}
                ref={field}
                onFocus={onFocus}
            />
            <Variables
                source={{
                    fixed: [
                        { text: '{{contact.name}}', label: 'Customer’s name' },
                        { text: '{{conversation.number}}', label: 'Conversation number' },
                    ],
                }}
                onInsert={insert}
                className="-mt-2 self-start"
            />
        </FormDrawer>
    );
}
