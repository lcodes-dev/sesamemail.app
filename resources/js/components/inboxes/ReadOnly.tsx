import { Link } from '@inertiajs/react';

import Icon from '@/components/ui/Icon';
import { useWorkspace } from '@/lib/hooks';

export function useInboxReadOnly() {
    return useWorkspace().locked.includes('mailboxes');
}

/** Inbox left the plan: conversations stay readable, but nothing can be answered or changed, and new email waits. */
export function ReadOnlyNotice({ compact = false, held = 0 }: { compact?: boolean; held?: number }) {
    const { base, role } = useWorkspace();

    return (
        <div
            role="status"
            className={`flex items-start gap-2.5 bg-warn-bg text-ui ${compact ? 'border-b border-line px-3.5 py-2.5' : 'rounded-control border border-warn-seed px-3.5 py-3'}`}
        >
            <Icon name="lock" className="mt-0.5 size-4 flex-none text-warn" />
            <span className="min-w-0 flex-1">
                <b className="font-semibold">Read-only.</b> Inbox isn’t in this workspace’s plan, so replies and changes
                are paused. Conversations are kept, and new email is kept too.
                {held > 0 && (
                    <>
                        {' '}
                        <b className="font-semibold">
                            {held === 1 ? '1 email has' : `${held} emails have`} arrived since.
                        </b>{' '}
                        Add Inbox to read {held === 1 ? 'it' : 'them'}.
                    </>
                )}
            </span>
            {role === 'owner' && (
                <Link href={`${base}/settings`} className="shrink-0 font-semibold text-accent">
                    Billing
                </Link>
            )}
        </div>
    );
}
