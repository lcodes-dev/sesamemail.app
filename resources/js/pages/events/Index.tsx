import { InfiniteScroll, router, usePage } from '@inertiajs/react';
import { Fragment, useState } from 'react';

import Button from '@/components/Button';
import Card from '@/components/Card';
import PageHeader from '@/components/PageHeader';
import Pill, { type Tone } from '@/components/Pill';
import AppLayout from '@/layouts/AppLayout';
import { dateTime } from '@/lib/format';
import { useWorkspace } from '@/lib/hooks';

interface EmailEvent {
    id: string;
    event_type: string;
    stream: 'transactional' | 'marketing' | 'external';
    recipient: string;
    detail: string | null;
    client_ref: string | null;
    payload: unknown;
    occurred_at: string;
}

interface Props {
    events: { data: EmailEvent[] };
    counts: { event_type: string; count: number }[];
}

const tones: Record<string, Tone> = {
    delivery: 'ok',
    open: 'info',
    click: 'info',
    send: 'neutral',
    delivery_delay: 'warn',
    bounce: 'bad',
    complaint: 'bad',
    reject: 'bad',
    rendering_failure: 'bad',
};

const label = (type: string) => (type.charAt(0).toUpperCase() + type.slice(1)).replace('_', ' ');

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
                            {label(event_type)} <span className="font-normal opacity-70">{count}</span>
                        </button>
                    ))}
                    <form
                        className="ml-auto flex gap-1.5"
                        onSubmit={(event) => {
                            event.preventDefault();
                            filter({ recipient: recipient.trim() || null });
                        }}
                    >
                        <input
                            type="search"
                            placeholder="Recipient"
                            aria-label="Filter by recipient"
                            value={recipient}
                            onChange={(event) => setRecipient(event.target.value)}
                            className="h-8 rounded-lg border border-line bg-surface px-2.5 text-[13px] outline-none focus:border-primary"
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
                    <table className="data-table">
                        <thead>
                            <tr>
                                <th>When</th>
                                <th>Event</th>
                                <th>Recipient</th>
                                <th className="max-md:hidden">Detail</th>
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
                                            <Pill tone={tones[event.event_type] ?? 'neutral'}>
                                                {label(event.event_type)}
                                            </Pill>
                                        </td>
                                        <td>
                                            {event.recipient}
                                            {event.stream === 'external' && (
                                                <span className="ml-1.5 text-[11.5px] text-ink-muted">
                                                    sent directly
                                                </span>
                                            )}
                                        </td>
                                        <td className="text-ink-muted max-md:hidden">{event.detail}</td>
                                    </tr>
                                    {open === event.id && (
                                        <tr>
                                            <td colSpan={4} className="bg-fill">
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
                {events.data.length === 0 && <p className="m-0 px-3.5 py-4 text-ink-muted">No events yet.</p>}
            </Card>
        </AppLayout>
    );
}
