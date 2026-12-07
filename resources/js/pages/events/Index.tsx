import { InfiniteScroll, router, usePage } from '@inertiajs/react';
import { Fragment, useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import EventPill, { EventDot } from '@/components/EventPill';
import AppLayout from '@/layouts/AppLayout';
import { clock, dateTime } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface EmailEvent {
    id: string;
    event_type: string;
    stream: 'transactional' | 'marketing' | 'external';
    recipient: string;
    client_ref: string | null;
    payload: unknown;
    occurred_at: string;
}

interface Props {
    events: { data: EmailEvent[] };
    counts: { event_type: string; count: number }[];
}

export default function Index({ events, counts }: Props) {
    const { base } = useWorkspace();
    const query = new URLSearchParams(usePage().url.split('?')[1]);
    const [recipient, setRecipient] = useState(query.get('recipient') ?? '');
    const [open, setOpen] = useState<string | null>(null);
    const filter = (changes: Record<string, string | null>) => {
        const params = Object.fromEntries(query);
        for (const [key, value] of Object.entries(changes)) {
            if (value) {
                params[key] = value;
            } else {
                delete params[key];
            }
        }
        router.get(`${base}/events`, params, { preserveState: true, replace: true });
    };
    const selected = query.get('event_type');

    return (
        <AppLayout title="Events">
            <PageHeader title="Events" description="What happened to every email, as SES reports it." />

            <Card flush>
                <div className="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2.5">
                    {counts.map(({ event_type, count }) => (
                        <button
                            key={event_type}
                            type="button"
                            aria-pressed={selected === event_type}
                            onClick={() => filter({ event_type: selected === event_type ? null : event_type })}
                            className="min-h-8 cursor-pointer rounded-full border border-line bg-surface px-3 text-[12.5px] font-semibold text-ink aria-pressed:border-ink aria-pressed:bg-ink aria-pressed:text-page"
                        >
                            <EventDot type={event_type} /> <span className="font-normal opacity-70">{count}</span>
                        </button>
                    ))}
                    <form
                        className="flex w-full gap-1.5 sm:ml-auto sm:w-auto"
                        onSubmit={(event) => {
                            event.preventDefault();
                            filter({ recipient: recipient.trim() || null });
                        }}
                    >
                        <input
                            type="search"
                            placeholder="Search by recipient"
                            aria-label="Filter by recipient"
                            value={recipient}
                            onChange={(event) => setRecipient(event.target.value)}
                            className="h-9 w-full rounded-lg border border-line bg-surface px-2.5 text-[13px] outline-none focus:border-primary sm:h-8 sm:w-56"
                        />
                    </form>
                </div>

                <InfiniteScroll
                    data="events"
                    manual
                    next={({ loading, fetch, hasMore }) =>
                        hasMore && (
                            <div className="border-t border-line p-3 text-center">
                                <Button variant="secondary" onClick={fetch} disabled={loading}>
                                    {loading ? 'Loading…' : 'Load more'}
                                </Button>
                            </div>
                        )
                    }
                >
                    <ul className="m-0 list-none p-0 md:hidden">
                        {events.data.map((event) => (
                            <li
                                key={event.id}
                                className="flex items-center gap-3 border-b border-divider px-3.5 py-2.5"
                            >
                                <span className="font-mono text-xs text-ink-muted">{clock(event.occurred_at)}</span>
                                <span className="min-w-0 flex-1">
                                    <b className="block truncate text-[13.5px]">{event.recipient}</b>
                                    {event.client_ref && (
                                        <span className="block truncate text-xs text-ink-muted">
                                            {event.client_ref}
                                        </span>
                                    )}
                                </span>
                                <EventPill type={event.event_type} />
                            </li>
                        ))}
                    </ul>
                    <table className="data-table max-md:hidden">
                        <thead>
                            <tr>
                                <th>When</th>
                                <th>Event</th>
                                <th>Recipient</th>
                            </tr>
                        </thead>
                        <tbody>
                            {events.data.map((event) => (
                                <Fragment key={event.id}>
                                    <tr
                                        className="cursor-pointer hover:bg-fill"
                                        onClick={() => setOpen(open === event.id ? null : event.id)}
                                    >
                                        <td className="whitespace-nowrap text-ink-muted">
                                            {dateTime(event.occurred_at)}
                                        </td>
                                        <td>
                                            <EventPill type={event.event_type} />
                                        </td>
                                        <td>
                                            {event.recipient}
                                            {event.stream === 'external' && (
                                                <span className="ml-1.5 text-[11.5px] text-ink-muted">
                                                    sent directly
                                                </span>
                                            )}
                                        </td>
                                    </tr>
                                    {open === event.id && (
                                        <tr>
                                            <td colSpan={3} className="bg-fill">
                                                <pre className="m-0 overflow-x-auto font-mono text-xs leading-relaxed">
                                                    {JSON.stringify(event.payload, null, 2)}
                                                </pre>
                                            </td>
                                        </tr>
                                    )}
                                </Fragment>
                            ))}
                        </tbody>
                    </table>
                </InfiniteScroll>
                {events.data.length === 0 && (
                    <p className="m-0 px-3.5 py-4 text-ink-muted">
                        {query.size > 0 ? 'No events match.' : 'No events yet.'}
                    </p>
                )}
            </Card>
        </AppLayout>
    );
}
