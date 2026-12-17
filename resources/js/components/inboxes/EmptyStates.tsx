import { Link } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Icon from '@/components/ui/Icon';
import { Kbd } from '@/components/ui/primitives';
import { UpdatePermissionsNotice } from '@/components/ui/Notice';
import PriorityBars from '@/components/inboxes/PriorityBars';
import type { CountedView, InboxRow } from '@/components/inboxes/InboxSelector';
import { number, when } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';
import type { Conversation, Priority } from '@/types';

const rank: Record<Priority, number> = { urgent: 0, high: 1, medium: 2, low: 3, none: 4 };

/** What to pick up next, while nothing is open. */
export function UpNext({
    rows,
    inbox,
    inboxes,
    counts,
    me,
    onOpen,
}: {
    rows: Conversation[];
    inbox?: InboxRow;
    inboxes: InboxRow[];
    counts: Record<CountedView, number>;
    me: string;
    onOpen: (conversation: Conversation) => void;
}) {
    const support = inbox ? inbox.kind === 'support' : false;
    const urgent = rows.filter((row) => row.priority === 'urgent' && row.status === 'open').length;
    const next = support
        ? rows
              .filter((row) => row.status === 'open' && (row.assignee_id === null || row.assignee_id === me))
              .sort((a, b) => rank[a.priority] - rank[b.priority])
        : rows.filter((row) => row.unread);
    const where = inbox?.name ?? 'your inboxes';

    return (
        <div className="grid h-full place-items-center overflow-auto p-6">
            <div className="flex w-full max-w-[360px] flex-col items-center gap-2 text-center">
                <span className="grid size-[52px] place-items-center rounded-2xl bg-(--section-inbox)">
                    <Icon name="inbox" className="size-6 text-bubble-ink" />
                </span>
                <h2 className="m-0 mt-2 font-display text-xl font-extrabold">Nothing open</h2>
                <p className="m-0 text-ui text-ink-muted">
                    Pick a {support ? 'conversation' : 'message'} to read it and reply.
                    <br />
                    {counts.unread > 0 ? `${number(counts.unread)} unread in ${where}` : `Nothing unread in ${where}`}
                    {urgent > 0 ? `, ${urgent} urgent.` : '.'}
                </p>
                {next.length > 0 && (
                    <div className="mt-3 w-full overflow-hidden rounded-card border border-line bg-surface text-left shadow-card">
                        <div className="flex justify-between border-b border-line px-3.5 py-2 text-xs font-semibold text-ink-muted">
                            {support ? 'Up next for you' : 'Unread'}
                            <span>{support ? 'By priority' : 'Newest first'}</span>
                        </div>
                        {next.slice(0, 3).map((row, index) => (
                            <button
                                key={row.id}
                                type="button"
                                onClick={() => onOpen(row)}
                                className="flex w-full cursor-pointer items-center gap-3 border-0 border-b border-line bg-transparent px-3.5 py-2.5 text-left text-ink last:border-b-0 hover:bg-fill"
                            >
                                {support ? (
                                    <PriorityBars priority={row.priority} />
                                ) : (
                                    <span className="size-2 rounded-full bg-primary" />
                                )}
                                <span className="min-w-0 flex-1">
                                    <b className="block truncate text-ui">{row.subject}</b>
                                    <span className="block truncate text-xs text-ink-muted">
                                        {row.customer_name ?? row.customer_email}
                                        {support && ` · #${row.number}`}
                                        {!inbox &&
                                            ` · ${inboxes.find((other) => other.id === row.inbox_id)?.name}`} ·{' '}
                                        {when(row.last_message_at)}
                                    </span>
                                </span>
                                {index === 0 && <Kbd>↵</Kbd>}
                            </button>
                        ))}
                    </div>
                )}
                <p className="m-0 mt-2 flex items-center gap-1.5 text-xs text-ink-muted">
                    <Kbd>j</Kbd> open the first <span className="w-2" />
                    <Kbd>/</Kbd> search
                </p>
            </div>
        </div>
    );
}

export function Empty({
    domains,
    updateUrl,
    canManage,
    onCreate,
}: {
    domains: { id: string; name: string }[];
    updateUrl: string | null;
    canManage: boolean;
    onCreate: () => void;
}) {
    const { base } = useWorkspace();
    const domain = domains[0]?.name ?? 'acme.io';

    return (
        <section className="max-w-[640px] overflow-hidden rounded-card border border-line bg-surface shadow-card">
            <div className="flex flex-col gap-3 p-4">
                <h2 className="m-0 font-display text-lg font-extrabold">Answer the email people send you</h2>
                <p className="m-0 text-ink-muted">
                    An inbox is an email address for your team. Messages sent to it show up here, and anyone on the team
                    can reply.
                </p>
                <div className="flex flex-col gap-1.5 rounded-xl bg-fill p-2.5">
                    <span className="px-1 text-xs font-semibold text-ink-muted">For example</span>
                    {[
                        ['support', 'customers asking for help'],
                        ['hello', 'replies to your newsletters and your contact form'],
                    ].map(([local, use]) => (
                        <div
                            key={local}
                            className="flex items-center gap-2.5 rounded-control border border-line bg-surface px-2.5 py-2"
                        >
                            <span className="grid size-6 place-items-center rounded-full bg-(--section-inbox)">
                                <Icon name="inbox" className="size-3.5" />
                            </span>
                            <code className="font-mono text-ui font-semibold">
                                {local}@{domain}
                            </code>
                            <span className="text-ui text-ink-muted">· {use}</span>
                        </div>
                    ))}
                </div>
                {!canManage ? (
                    <p className="m-0 text-ui">Ask an owner, admin or developer to create an inbox.</p>
                ) : domains.length > 0 && updateUrl ? (
                    <UpdatePermissionsNotice
                        url={updateUrl}
                        title="First, let Sesame receive email in your AWS account."
                        actionLabel="Update the Sesame stack ↗"
                        stacked
                    >
                        Update the Sesame stack in the AWS console, then come back here. It takes about a minute.
                    </UpdatePermissionsNotice>
                ) : domains.length > 0 ? (
                    <span>
                        <Button onClick={onCreate}>Create inbox</Button>
                    </span>
                ) : (
                    <p className="m-0 text-ui">
                        An inbox needs a verified domain.{' '}
                        <Link href={`${base}/identities?add=domain`} className="font-semibold text-ink">
                            Add a domain
                        </Link>{' '}
                        first.
                    </p>
                )}
            </div>
            <footer className="border-t border-line px-3.5 py-2.5 text-xs text-ink-muted">
                Email arrives through Amazon SES, in your own AWS account.
            </footer>
        </section>
    );
}
