import { Link, router } from '@inertiajs/react';
import { useEffect, useEffectEvent, useState } from 'react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import Icon from '@/components/ui/Icon';
import LoadMore from '@/components/ui/LoadMore';
import Pill, { type Tone } from '@/components/ui/Pill';
import { dateTime, number } from '@/lib/format';
import { useQuery, useWorkspace } from '@/lib/hooks';
import { label } from '@/lib/labels';

export interface RecipientSummary {
    all: number;
    opened: number;
    clicked: number;
    bounced: number;
    failed: number;
    skipped: number;
    queued: number;
}

export interface RecipientRow {
    id: string;
    contact_id: string | null;
    email: string;
    name: string | null;
    status: string;
    engagement: string;
    variant_label: string;
    last_error: string | null;
    sent_at: string | null;
    updated_at: string;
}

const engagementTones: Record<string, Tone> = {
    clicked: 'ok',
    opened: 'info',
    delivered: 'ok',
    bounced: 'bad',
    complained: 'bad',
};

const engagementLabels: Record<string, string> = {
    clicked: 'Clicked',
    opened: 'Opened',
    delivered: 'Delivered',
    bounced: 'Bounced',
    complained: 'Complained',
};

export default function CampaignRecipients({
    path,
    summary,
    rows,
}: {
    path: string;
    summary: RecipientSummary;
    rows: { data: RecipientRow[] };
}) {
    const { base } = useWorkspace();
    const query = useQuery();
    const selected = query.get('recipient_status') ?? 'all';
    const kept = query.get('recipient_q') ?? '';
    const [search, setSearch] = useState(kept);

    useEffect(() => setSearch(kept), [kept]);

    const find = useEffectEvent(() => {
        const params: Record<string, string> = {};
        if (selected !== 'all') {
            params.recipient_status = selected;
        }
        if (search.trim()) {
            params.recipient_q = search.trim();
        }
        router.get(path, params, { preserveState: true, preserveScroll: true, replace: true });
    });

    useEffect(() => {
        if (search.trim() === kept) {
            return;
        }
        const timer = setTimeout(find, 300);

        return () => clearTimeout(timer);
    }, [search, kept]);

    const hrefFor = (status: string) => {
        const params = new URLSearchParams();
        if (status !== 'all') {
            params.set('recipient_status', status);
        }
        if (search.trim()) {
            params.set('recipient_q', search.trim());
        }
        const queryString = params.toString();

        return queryString ? `${path}?${queryString}` : path;
    };

    const tabs = [
        { key: 'all', label: 'All', count: summary.all },
        { key: 'opened', label: 'Opened', count: summary.opened },
        { key: 'clicked', label: 'Clicked', count: summary.clicked },
        { key: 'bounced', label: 'Bounced', count: summary.bounced },
        { key: 'failed', label: 'Didn’t go out', count: summary.failed },
        { key: 'skipped', label: 'Skipped', count: summary.skipped },
        { key: 'queued', label: 'Queued', count: summary.queued },
    ].filter((tab) => tab.key === 'all' || tab.count > 0 || tab.key === selected);

    return (
        <Card title="Recipients" flush>
            <div className="flex flex-wrap items-center gap-1.5 border-b border-line px-3 py-2.5">
                {tabs.map((tab) => (
                    <Link
                        key={tab.key}
                        href={hrefFor(tab.key)}
                        preserveScroll
                        preserveState
                        aria-current={selected === tab.key ? 'true' : undefined}
                        className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-ui font-semibold no-underline hover:no-underline ${
                            selected === tab.key
                                ? 'border-transparent bg-fill text-ink'
                                : 'border-line text-ink-muted hover:text-ink'
                        }`}
                    >
                        {tab.label}
                        <span className="font-normal tabular-nums">{number(tab.count)}</span>
                    </Link>
                ))}
                <label className="ml-auto flex h-9 w-56 items-center gap-2 rounded-control border border-line bg-surface px-2.5 text-ui focus-within:border-primary max-sm:w-full">
                    <Icon name="search" className="size-3.5 flex-none text-ink-muted" />
                    <input
                        type="search"
                        aria-label="Search by email or name"
                        placeholder="Search by email or name"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                        className="w-full min-w-0 border-0 bg-transparent p-0 text-ui outline-none placeholder:text-ink-muted"
                    />
                </label>
            </div>

            {summary.failed > 0 && (
                <div className="flex flex-wrap items-center gap-2 border-b border-line bg-subtle px-3 py-2 text-ui">
                    <span className="min-w-0 flex-1 text-ink-muted">{number(summary.failed)} didn’t go out.</span>
                    <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => router.post(`${path}/discards`, {}, { preserveScroll: true })}
                    >
                        Discard
                    </Button>
                    <Button size="sm" onClick={() => router.post(`${path}/retries`, {}, { preserveScroll: true })}>
                        Retry all
                    </Button>
                </div>
            )}

            <LoadMore key={query.toString().replace(/&?page=\d+/, '')} data="recipient_rows">
                <table className="data-table">
                    <thead>
                        <tr>
                            <th>Recipient</th>
                            <th>Status</th>
                            <th className="max-md:hidden">Detail</th>
                            <th className="text-right max-sm:hidden">When</th>
                        </tr>
                    </thead>
                    <tbody>
                        {rows.data.map((row) => {
                            const href = row.contact_id ? `${base}/contacts/${row.contact_id}` : null;
                            const shown = row.engagement || row.status;
                            const tone = row.engagement ? engagementTones[row.engagement] : undefined;
                            const text = row.engagement
                                ? (engagementLabels[row.engagement] ?? label(row.engagement))
                                : label(row.status);

                            return (
                                <tr key={row.id}>
                                    <td className="max-w-0">
                                        {href ? (
                                            <Link href={href} className="block truncate font-semibold text-ink">
                                                {row.email}
                                            </Link>
                                        ) : (
                                            <span className="block truncate font-semibold text-ink">{row.email}</span>
                                        )}
                                        {row.name && (
                                            <span className="block truncate text-ui text-ink-muted">{row.name}</span>
                                        )}
                                    </td>
                                    <td>
                                        <span className="flex flex-wrap items-center gap-1.5">
                                            <Pill tone={tone} status={row.engagement ? undefined : shown}>
                                                {text}
                                            </Pill>
                                            {row.variant_label && (
                                                <Pill tone="neutral">Variant {row.variant_label}</Pill>
                                            )}
                                        </span>
                                    </td>
                                    <td className="max-w-0 truncate text-ui text-ink-muted max-md:hidden">
                                        {row.last_error}
                                    </td>
                                    <td className="text-right text-ui whitespace-nowrap text-ink-muted max-sm:hidden">
                                        {dateTime(row.sent_at ?? row.updated_at)}
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            </LoadMore>
            {rows.data.length === 0 && (
                <p className="m-0 px-3.5 py-4 text-ink-muted">
                    {kept
                        ? `Nobody matches “${kept}”.`
                        : selected !== 'all'
                          ? 'Nobody in this group.'
                          : 'No recipients yet.'}
                </p>
            )}
        </Card>
    );
}
