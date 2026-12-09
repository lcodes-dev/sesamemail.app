import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Button from '@/components/Button';
import Drawer from '@/components/Drawer';
import Menu from '@/components/Menu';
import PageHeader from '@/components/PageHeader';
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
                        Answers your team sends often. Type <kbd className="rounded bg-fill px-1 font-mono">/</kbd> in a
                        reply to use one.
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
                                <span className="block truncate text-[13px] text-ink-muted">{reply.body}</span>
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
    const submit = () => {
        const options = { preserveScroll: true, onSuccess: onClose };
        if (reply) {
            form.put(`${path}/${reply.id}`, options);
        } else {
            form.post(path, options);
        }
    };
    const input =
        'rounded-lg border border-line bg-surface px-3 text-base outline-none focus:border-primary aria-invalid:border-bad sm:text-sm';

    return (
        <Drawer
            title={reply ? `Edit ${reply.name}` : 'Add saved reply'}
            onClose={onClose}
            footer={
                <Button onClick={submit} disabled={form.processing}>
                    Save
                </Button>
            }
        >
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
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        aria-invalid={form.errors.name !== undefined}
                        placeholder="refund"
                        className={`${input} h-10`}
                    />
                    {form.errors.name && <span className="text-[13px] text-bad">{form.errors.name}</span>}
                </label>
                <label className="flex flex-col gap-1.5">
                    <span className="text-[13px] font-semibold">Reply</span>
                    <textarea
                        value={form.data.body}
                        onChange={(event) => form.setData('body', event.target.value)}
                        aria-invalid={form.errors.body !== undefined}
                        rows={8}
                        className={`${input} py-2`}
                    />
                    <span className="text-[13px] text-ink-muted">
                        {'{{contact.name}}'} and {'{{conversation.number}}'} are filled in when you use it.
                    </span>
                    {form.errors.body && <span className="text-[13px] text-bad">{form.errors.body}</span>}
                </label>
            </form>
        </Drawer>
    );
}
