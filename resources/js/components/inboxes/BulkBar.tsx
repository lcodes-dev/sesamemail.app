import { router } from '@inertiajs/react';
import { useMemo, useState } from 'react';

import type { Member } from '@/components/inboxes/ConversationPane';
import Icon from '@/components/ui/Icon';
import { meFirst } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { InboxKind } from '@/types';

export default function BulkBar({
    ids,
    all,
    kinds,
    members,
    me,
    onSelectAll,
    onClear,
}: {
    ids: string[];
    all: number;
    kinds: Set<InboxKind | undefined>;
    members: Member[];
    me: string;
    onSelectAll: () => void;
    onClear: () => void;
}) {
    const { base } = useWorkspace();
    const [assigning, setAssigning] = useState(false);
    const support = !kinds.has('shared');
    const shared = !kinds.has('support');
    const apply = (change: Record<string, string | boolean>) =>
        router.post(`${base}/conversation-batches`, { ids, ...change }, { preserveScroll: true, onSuccess: onClear });
    const action =
        'flex h-7 cursor-pointer items-center gap-1.5 rounded-md border-0 bg-transparent px-2 text-ui font-semibold text-page hover:bg-white/10';
    const ordered = useMemo(() => meFirst(members, me), [members, me]);

    return (
        <div className="absolute inset-x-2.5 bottom-2.5 z-20 flex items-center gap-1 rounded-xl bg-ink px-2.5 py-1.5 text-page shadow-float">
            <span className="mr-1 flex items-center gap-2 text-ui font-semibold">
                <span className="grid size-4 place-items-center rounded bg-primary text-[10px] text-primary-ink">
                    −
                </span>
                {ids.length} selected
            </span>
            {ids.length < all && (
                <button
                    type="button"
                    onClick={onSelectAll}
                    className="mr-auto cursor-pointer border-0 bg-transparent px-1 text-ui font-semibold text-honey"
                >
                    Select all {all}
                </button>
            )}
            <span className="ml-auto flex items-center">
                {support && (
                    <span className="relative">
                        <button type="button" className={action} onClick={() => setAssigning(!assigning)}>
                            <Icon name="person" className="size-3.5" /> Assign
                        </button>
                        {assigning && (
                            <div className="absolute bottom-full left-0 mb-2 flex min-w-44 flex-col rounded-control border border-line bg-surface p-1 text-ink shadow-float">
                                {ordered.map((member) => (
                                    <button
                                        key={member.id}
                                        type="button"
                                        onClick={() => apply({ assignee_id: member.id })}
                                        className="cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-ui font-semibold hover:bg-fill"
                                    >
                                        {member.id === me ? 'Me' : member.name}
                                    </button>
                                ))}
                                <button
                                    type="button"
                                    onClick={() => apply({ unassign: true })}
                                    className="cursor-pointer rounded-lg border-0 bg-transparent px-2.5 py-1.5 text-left text-ui text-ink-muted hover:bg-fill"
                                >
                                    Unassign
                                </button>
                            </div>
                        )}
                    </span>
                )}
                <button type="button" className={action} onClick={() => apply({ status: 'closed' })}>
                    <Icon name={support ? 'check' : 'archive'} className="size-3.5" />
                    {support ? 'Close' : shared ? 'Archive' : 'Close'}
                </button>
                {!support && (
                    <button type="button" className={action} onClick={() => apply({ unread: false })}>
                        <Icon name="mail" className="size-3.5" /> Read
                    </button>
                )}
                <button type="button" className={action} onClick={() => apply({ status: 'spam' })}>
                    <Icon name="spam" className="size-3.5" /> Spam
                </button>
                <button type="button" aria-label="Clear selection" className={action} onClick={onClear}>
                    <Icon name="close" className="size-3.5" />
                </button>
            </span>
        </div>
    );
}
